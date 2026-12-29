// Package item defines item definitions, equipment slots, item instances,
// merchant offer definitions, and JSON loaders for item and merchant catalogs.
//
// Invariants:
//   - Loaded ItemCatalog and MerchantCatalog definitions are immutable at
//     runtime; each inventory instance receives its own ItemID UUID.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package item
