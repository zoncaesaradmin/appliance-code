# unitlocator

`unitlocator` formats the human-facing locator of a residential unit from two
strings: a premise code and a portion code.

```go
name, err := unitlocator.Format("T12A", "308")
// name == "T12A-308"
```

The package preserves leading zeroes, trims only leading and trailing
whitespace, and reserves `-` as the display separator. It does not know about
unit IDs, zonities, persistence, or building metadata. A service should load a
unit by its ID and pass its stored premise and portion values to `Format`.

For UI previews, call `Format` as the user edits the two fields and display the
result as `premise-portion` when validation succeeds.
