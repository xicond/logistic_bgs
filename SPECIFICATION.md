# Gobal

- this project is mean to migrate other jsp + jasper project to gin gonic + vue3
- refer to SPEC.md for technical description
- database will use postgres
- target deploy linux
- create Dockerfile for compilation target windows
- look for popular common library for any feature as possible (so that it's maintainable by community)
- add proper .gitignore
- never use fallback before confirmation, code in ideal condition, for non-ideal please do confirmation by multiple choices questions
- validations(input and permission) must both in client and server side, client side may simple validations, but server side must has all client side validations and all more complex validations.

## Golang (server side)

- go version >=1.26.8+
- my local use 1.24.2, docker dhi.io/golang:1.27.5, target >=1.26.8+, so use docker compose
- do code in ./gin folder
- use gin gonic as restful framework
- use go.work, go workspace as microservice to seperate binary each endpoint as different app to reduce size
- separate router.go per go.work separation
- plan to design as microservice, other route may create in rust, zig, etc, while authentication password in gin
- use best practice in gin gonic
- avoid same struct with different name
- Single Source of Truth / Centralize logic, do not repeat same logic in different place
- minimize GC pressure di Golang
- Use GOGC and GOMEMLIMIT (Tuning Runtime)
- minimize memory footprint
- apply coroutine if has multiple DB or I/O as possible
- use wg.Go for concurrent operation that not hit and run
- optimize for speed and concurrent connection
- use all feature context WITHCONTEXT in gorm or http or any io to detect cancelled request
- minimize latency
- Use sync.Pool for Reusable Object
- Utilize Pre-Allocation (make with Capacity) careful with unlimited slice or array
- optimize query using concurrency with Connection Pool
- do proper validation and error messages in response `{status:false,errors:{fieldname1:[:error1,error2],fieldname2:[:error1,error2]}}`
- do proper validation on linked tables id as well (example when insert quotation, check if client exist while allow empty client id)
- optimize DB connection pool and settings
- always create unit test and e2e test ("github.com/stretchr/testify/assert", "net/http/httptest") (coverage 100%)
- add e2e tests in folder gin/e2e
- always add docBlockComment and params for struct func
- always use docker-compose for test, compilation and runtime
- untuk docker selalu gunakan --context=kiri kecuali untuk deployment to staging/production or release or push to repo
- create docker tools service on demand to generate compiled executable to ./gin/dist
- use postgres server, optimize the usage for concurrency and speed
- use go-playground/validator/v10 for form validator
- use joho/godotenv: to define all configuration, and put in docker compose env
- use reportbro editor for reporting

## HTTP

- configurable baseUrl in env
- Auth using bearier: secret token
- JWT_SECRET & REFRESH_SECRET using .pem (only pem file) file of openssl
- create GET /api/ping return `{"message":"pong"}`
- able to generate and login by refresh token too
- the restful contain basic interface: login (rate limiter use redis), ping as public url
- connection to redis must singleton
- add go pprof for development
- all Permission of RBAC is handled in `gin/apps/auth-fasthttp/matcher.go`

## Menu / Frontend vue

- Use Vue3 typescript and use ElementFE and use pwa workbox,
- use best practice in vue3 and typescript also ElementFE
- use all features from vue3 and ElementFE first before use css or any custom code
- use typescript strict type, if possible avoid type any
- optmize vue for LCP, INP, FCP, speed and memory footprint
- vue: always use latest stable version libraries (no beta)
- allow theme light and dark, system default
- vue form: consider input tab index when user hit tab should go to next field, similar if user hit shift+tab should go to previous field for every input element in web form, use this as default behavior.
- vue ts: separate and grouping endpoint to hit in services
- vue: apply abortable request to save resources
- show each input error message returned by server, if possible scroll to first error field and focus to it.
- vue: consider mobile responsive layout and theme dark/light (utilize @vueuse/core), mobile cannot hover
- When updating NPM packages, prioritize making them direct dependencies (dependencies or devDependencies) without using overrides (or resolution pinning), unless dealing with a Breaking Major Version or upstream conflict that strictly mandates it.
- for table / list, if not asked, use element plus table sequence index instead of show ID auto increment
- input type: follow Table stracture, if enum then dropdown, if string then input, if ID to other table then select/searchable with server filter/pagination.
- vue: All client `localStorage` interactions must be centralized in dedicated Pinia stores.
- vue: Direct, ad-hoc calls to `localStorage.getItem()` / `localStorage.setItem()` inside arbitrary UI views or individual components are strictly prohibited.

## Database

- use asymetric password hash encryption in DB with salt
- create default user login admin/password
- optimize index
- use Concurrent GORM
- use all feature context WITHCONTEXT in gorm or any io to detect cancelled request
- optimize usage of gorm .save vs .update
- stick to gorm model instead of manual s.db.table('tablename')
- gorm, use necessary softdelete
- best practice gorm model and validator (also for relationship if it's user input or reference like user select client_id)
- gorm: separate each struct model per name table to make it easy to maintain and read.
- gorm: always optimize n+1 preload() vs join(), if possible using subQuery where exists(subQuery) similar for laraver whereHas
- minimize latency

## Docker Compose

- postgres, utilize stored procedure if possible
- optimize postgres setting DB for huge concurrency and async in newest version
- server (gin) if possible use docker-compose.sync.yml for development (watch for api gin changes recompilation)
- redis
- client (vue)
- binary compiler to production tool (manual invoke only)
- test: utilize as well manual invoke test tool, go vet, go test, go pprof

## ORM

- still using ORM
- use lazy load and eager load
- use transaction if impact multiple insert update query

## Deployment (blue green)

- use blue green deployment for release to production (microservices)
- blue green may use in load balance transition 50% ~ 50%
- take care versioning api dan client PWA dan SPA when both blue green exist

### documentation

- task that done, immediately put in CHANGELOG.md ( done only )
- use escape char properly for markdown, example `\[Done\]` instead of `[Done]`
- create postman json (./gin/docs/postman/), and always update it
- postman: add sample response 200 for GET, 200 and 400 for POST, PATCH, DELETE
- postman: grouping GET, POST, PATCH, DELETE to the name of endpoint CRUD
- postman: add pre-script login, test script for every endpoint

## Flutter / Mobile app

- try to use flutter isolates for heavy processing
- battery save friendly
- plan to use gRPC
- ManagedChannel.idleTimeout(2, TimeUnit.MINUTES)
- Aplikasi Masuk Background: channel.shutdown()
- Aplikasi Masuk Foreground: Inisialisasi ulang ManagedChannel atau biarkan on-demand saat view pertama memanggil data.
- Logout must channel.shutdown()

## Operation plan

### Logistics Activities

1. Collection & Door-to-Door Transport: Secure transport managing collection from origin points (e.g., Benete) through to final destination delivery with 24-hour
2. Packaging & Sealing
3. Airfreight Execution: Transporting high-value commodities (such as silver bullion) via commercial or specialized carriers (e.g., Seaplane/Garuda domestically, and SQ/CX internationally)
4. Customs Clearance: Handling mandatory documentation and processing for customs at both origin and destination borders.
5. Vaulting & Storage: Secure overnight holding and storage of high-value shipments inside protected vaults.
6. Armed Security Escort: Optional deployment of additional security assets, including extra secure vehicles, police guard personnel, and airport overnight protection.

## Pricing Methods

- Fixed Base Price per Shipment: A flat baseline fee charged per routing to cover core logistics and operational overhead.
- Tiered Weight Brackets (Handling): Fixed handling fee blocks scaled according to total shipment weight ranges (e.g., 500Kgs–2000Kgs, 2000Kgs–3000Kgs, 3000Kgs–5000Kgs UP).
- Tiered Weight Brackets (Airfreight per Kg): Variable per-kg freight costs that decrease as weight tiers increase (e.g., 10Kg–99Kg, 100Kg–499Kg, 500Kg–999Kg, 1000Kg Up).
- Flat Rate per Kg: A uniform variable rate charged per kilogram of chargeable weight.
- Value-Based Percentage with Surcharge: Insurance calculation derived from a percentage of the total declared value plus a fixed percentage surcharge
- Time-Based / Duration Pricing: Fees billed per unit of time (e.g., vaulting storage charged per shipment per night).
- Fixed Add-On Fees: Standard flat fees for documentation and terminal handling (e.g., MAWB preparation fee or cargo terminal fees per kg).

## Mapping Activities to Pricing

End-to-End Transport Execution:

- Mapped to Base Price per Shipment for domestic routes.
- Mapped to Handling Charge Tiers based on total weight brackets for international routes.

Air Carriage:

- Mapped to Airfreight/kg flat rates (domestic) or Tiered Airfreight Rate per Kg based on weight brackets (international).
Airport Handling & Documentation:
- Mapped to Cargo Terminal Fee (billed per kg) and MAWB Fee (fixed flat fee).
Secure Storage:
- Mapped to Vaulting/shipment/night charges.
Risk Mitigation:
- Mapped to Transit Insurance calculated dynamically from the client's declared value of goods.
Escort & Protection Services:
- Mapped to Additional Charge Security (Optional) covering armed guards, convoy vehicles, and overnight airport handling.
