# sendspin-go (protocol and sync only)

The `pkg/protocol` and `pkg/sync` packages of
[sendspin-go](https://github.com/Sendspin/sendspin-go) v1.8.2, the only two echod
imports, with one change: `MetadataState` carries the metadata role's optional
`uri` and `media_type`, which a server can send to say where the media comes from
(proposed for the Sendspin specification's metadata role). The release decodes
`server/state` into a struct without them, so a client never sees them.

echod points at this copy with a `replace` in its go.mod. Once a sendspin-go
release has the fields, drop the replace and this directory.

Apache License 2.0, as upstream (LICENSE).
