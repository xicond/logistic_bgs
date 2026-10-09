module logistic_bgs/apps/auth-fasthttp

go 1.26.8

require (
	github.com/golang-jwt/jwt/v5 v5.3.1
	github.com/valyala/bytebufferpool v1.0.0
	github.com/valyala/fasthttp v1.70.0
	logistic_bgs/pkg v0.0.0
)

require (
	github.com/andybalholm/brotli v1.2.1 // indirect
	github.com/klauspost/compress v1.18.7 // indirect
)

replace logistic_bgs/pkg => ../../pkg
