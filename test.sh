#!/usr/bin/env bash
cd /Users/dev/autobytaste/taste-code/rust && cargo clippy --workspace --all-targets -- -D warnings 2>&1
