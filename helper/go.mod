module github.com/ozykhan/iina-airplay/helper

// Stay on Go 1.26 for now: helpers built with Go 1.27 need macOS 13, and the
// README promises macOS 12. packaging/check-upstream.mjs watches for patches.
go 1.26.12
