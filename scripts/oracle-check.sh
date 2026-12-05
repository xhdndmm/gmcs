#!/usr/bin/env bash
# Reproducible packet-oracle smoke check: compare every registered oracle
# fixture, then run the protocol/server tests that consume it.
set -euo pipefail
export PATH="${HOME}/tools-go/go/bin:${PATH}"
go test ./internal/protocol/... ./internal/protocol/oracle/... -count=1
go test ./internal/server -run 'Oracle|Packet' -count=1
