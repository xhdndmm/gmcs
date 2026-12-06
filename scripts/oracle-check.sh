#!/usr/bin/env bash
#[https://github.com/xhdndmm/gmcs]
#MIT License
#Copyright (c) 2026 喜欢电脑的猫咪
#
# Reproducible packet-oracle smoke check: compare every registered oracle
# fixture, then run the protocol/server tests that consume it.
set -euo pipefail
export PATH="${HOME}/tools-go/go/bin:${PATH}"
go test ./internal/protocol/... ./internal/protocol/oracle/... -count=1
go test ./internal/server -run 'Oracle|Packet' -count=1
