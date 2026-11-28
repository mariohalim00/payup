1. Updated technology stack
Proposed stack
Web-first · API-first

Frontend

    React

    Vite + Vite+

    TypeScript

    Bun

    shadcn/ui

    Tailwind CSS

    TanStack Router

    TanStack Query

    Zustand

    React Hook Form + Zod

Backend

    Go

    Chi / net/http

    PostgreSQL

    sqlc + pgx

    Redis

    Asynq

    OpenAPI 3.1

    Scalar API Reference

Receipt processing

    OCR provider abstraction

    Google Document AI / AWS Textract

    S3-compatible storage

    Background processing workers

Infrastructure

    Docker

    Docker Compose

    GitHub Actions

    OpenTelemetry

    Sentry

A few choices worth explaining:

    TanStack Router: I prefer it for a fairly complex application with nested trip pages, expense details, and authenticated routes.

    TanStack Query: Handles server state and caching.

    Zustand: Only for local UI state, such as an expense draft or item-selection interface.

    shadcn/ui: Excellent for building a polished dashboard without being locked into a component library's design decisions.

    Bun: Use it as your package manager and development runtime for the frontend. It doesn't need to dictate your backend runtime.

For Vite+, I'd keep its tooling conventions in a separate configuration layer so your application isn't unnecessarily coupled to its tooling. 
2. Backend self-documentation: OpenAPI + Scalar

This is something I'd make a first-class requirement rather than an afterthought.

I'd expose:

Endpoint
	

Purpose

/api/v1/...
	

Actual API

/openapi.json
	

Generated OpenAPI specification

/docs
	

Scalar interactive API documentation

/health
	

Health check

/ready
	

Readiness check

API documentation
Self-hosted

Scalar gives you:

    Searchable endpoint documentation.

    Request and response schemas.

    Authentication configuration.

    Interactive API testing.

    Generated code examples.

    See Scalar API Reference .

How I'd implement it in Go

There are two approaches:

Option A: OpenAPI-first (my preference)

    Define your API contract in OpenAPI YAML.

    Generate Go request/response types and server interfaces.

    Implement handlers against those interfaces.

    Generate the TypeScript client.

    Serve the specification through Scalar.

Useful tooling to investigate:

    oapi-codegen for Go code generation.

    openapi-typescript for frontend types.

    openapi-fetch for typed HTTP requests.

    Scalar for documentation.

Option B: Code-first

Use a Go framework/library that generates OpenAPI from your handlers and schemas.

For example, Huma is worth investigating if you want a more integrated Go experience.

Personally, I'd choose Option A because your frontend and backend are deliberately separate. The API contract becomes the agreement between the two projects.

Also, don't maintain a separate Swagger document manually. The contract should


## stories
- as a user i want to go on a trip with my friends (other users) and track my expenses
- as a user i want to be able to split the bill on an expense entry amongst my friend
- as a user when i split the bill i can do so equally, by percentage, by amounts, by items consumed (see splitwise and tricount feature and add split by items)
- as a user i want to be able to upload the bill and let the OCR do the work to list out the amount of items where i can split by items consumed
- as a user i want the taxes, service fee or any other additional fees to be handled/calculated fairly and automatically by the system
- as a user i want the app to support all currencies of the world 

## tech requirement
- design the database it must be performant when querying and writing etc.
- app must be also secure
- must have authentication too
