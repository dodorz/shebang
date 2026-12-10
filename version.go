package main

// version is the default version recorded in source. Builds and releases
// override it via: -ldflags "-X main.version=<tag>". The value must match the
// VERSION file (enforced by TestVersionMatchesFile and the release workflow).
var version = "0.2.1"
