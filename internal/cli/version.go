package cli

// Version is the semantic version reported by `abyss --version`. Builds may
// override it with -ldflags "-X abyss/internal/cli.Version=x.y.z".
var Version = "0.1.0"
