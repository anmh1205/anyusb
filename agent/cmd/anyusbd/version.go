package main

// agentVersion is set at build time with -ldflags "-X main.agentVersion=x.y.z";
// scripts/build.ps1 takes it from desktop/package.json.
var agentVersion = "dev"
