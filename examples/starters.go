// Package examples ships the framework sources used in the runtime conformance suite.
package examples

import "embed"

//go:embed reference-agent/main.go reference-agent/health_test.go reference-agent/Dockerfile reference-agent/capabilities.json
//go:embed framework-workers/*.py framework-workers/*.ts framework-workers/Dockerfile framework-workers/.dockerignore framework-workers/capabilities.json
//go:embed framework-workers/*/application.py framework-workers/*/requirements.txt framework-workers/*/requirements.in
//go:embed framework-workers/*/application.ts framework-workers/*/package.json framework-workers/*/package-lock.json framework-workers/vercel/Dockerfile
var Starters embed.FS
