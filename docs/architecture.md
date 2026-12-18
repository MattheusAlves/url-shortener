# URL shortener architecture

The [implementation plan](../IMPLEMENTATION_PLAN.md) starts with one Go process and PostgreSQL. The diagram shows the production design. Dashed arrows mark optional analytics.

```mermaid
flowchart TB
    visitor["Browser"] -->|"GET /{code}"| lb
    client["Authenticated API client"] -->|"Create or disable a link"| lb
    lb["TLS load balancer"] --> mux

    subgraph service["Stateless Go service · 2+ replicas"]
        mux["net/http · ServeMux"]
        mux --> redirect["Public redirect handler"]
        mux --> auth["API token and ownership checks"]
        auth --> manage["Link management"]
    end

    redirect -->|"1. Look up code"| redis[("Redis · shared cache")]
    redirect -->|"2. On miss or cache failure"| db[("PostgreSQL · source of truth")]
    redirect -->|"3. Cache active results"| redis
    manage -->|"Create or disable"| db
    manage -->|"Invalidate after disable commits"| redis

    redirect -.->|"Successful GET"| queue["Bounded event queue"]
    queue -.-> worker["Analytics worker"]
    worker -.-> stats[("Analytics storage")]
```

## Package boundaries

We chose a hexagonal architecture with separate domain and application packages. Keeping both in one package would require fewer imports. We chose the split so we can test link rules independently and see which decisions belong to a use case.

| Package | Responsibility |
|---|---|
| `internal/domain/links` | Define the link entity, validate destinations and codes, and determine whether a link is active at a given time. |
| `internal/application/links` | Coordinate creation, resolution and disabling. Define the storage and cache interfaces (outbound ports) as each use case needs them. |
| `internal/adapters/inbound/httpapi` | Route and authenticate requests, decode JSON, call use cases and translate results into HTTP responses. |
| `internal/adapters/outbound/postgres` | Implement durable storage and translate database errors into outcomes the application understands. |
| `internal/adapters/outbound/redis` | Implement cache lookups, writes and invalidation starting in phase 3. |
| `cmd/server` | Load configuration, wire concrete adapters into the application and manage the HTTP server lifecycle. |

**Dependency rule.** The domain imports no other project packages. The application depends on the domain. Adapters can import application and domain types. Only the composition root in `cmd/server` needs to know which concrete adapters to connect.

For example, when two requests generate the same code, the domain can tell whether the code has a valid format. PostgreSQL enforces uniqueness, and its adapter reports a collision. The application decides whether to retry. This lets us test the retry limit with a fake repository and test uniqueness separately against PostgreSQL.

## Following a short link

```mermaid
sequenceDiagram
    participant B as Browser
    participant G as Go service
    participant R as Redis
    participant P as PostgreSQL
    participant D as Destination site
    B->>G: GET /aB3x9Km2
    G->>R: Look up code
    alt Active cache hit
        R-->>G: Destination and expiry
    else Cache miss or Redis unavailable
        G->>P: Look up active, unexpired link
        P-->>G: Destination, no match or error
        opt Active link and Redis available
            G->>R: Cache until expiry or 60 seconds, whichever comes first
        end
    end
    alt Active link
        G-->>B: 302 Found with Location
        B->>D: Request destination directly
    else Unknown, disabled or expired
        G-->>B: 404 Not Found
    else Lookup failed or fallback capacity exhausted
        G-->>B: 503 Service Unavailable
    end
```

## Consistency and availability

- **Creation** returns 201 only after PostgreSQL commits the unique eight-character code. The first redirect populates Redis.
- **Disabling** invalidates the cached code after commit. A failed eviction or concurrent cache fill can leave a disabled link accessible for up to 60 seconds. Redirects use `Cache-Control: no-store` to prevent additional browser or edge caching.
- **Redis outages** trigger a bounded fallback to PostgreSQL. Concurrent requests for the same missing code share one lookup per Go instance.
- **Analytics** runs asynchronously. A full event queue can drop events, and the service counts those drops. HEAD requests do not generate click events.
