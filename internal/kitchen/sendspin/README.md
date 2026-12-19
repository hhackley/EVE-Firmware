This directory reuses the AGPL-3.0 Go implementation from
`github.com/ygelfand/libcountertop/pkg/audio/sendspin` at `61a2eb9aba8b`.
See the repository LICENSE. Kitchen uses the existing renderer, clock,
decoders and queue. The pinned module exports the inbound listener only.
Kitchen includes the session sources to add an outbound connection without
starting the LANovo listener or advertising the terminal on the network.
