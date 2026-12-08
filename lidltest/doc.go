// Package lidltest holds test doubles and factories for code that depends on the lidl package:
// FakeTransport and FakeClock replace the network and the clock of the real client, Harness wires
// them together with a fake store API key, and the factory functions build fictional Lidl payloads
// and pages.
package lidltest
