package rexenv

import "testing"

func TestFromWhoamiUsesTailscaleNameAndBlock(t *testing.T) {
	out := []byte(`{"session_id":"session:1","block_id":"block:2","tailscale":{"state":"running","dns_name":"my-rex.example.ts.net."}}`)
	o := fromWhoami(out, "fallback-host", "block:env")
	if o.Host != "my-rex.example.ts.net" || o.Session != "session:1" || o.Block != "block:2" {
		t.Fatalf("origin=%+v", o)
	}
}

func TestFromWhoamiFallsBackWithoutTailscale(t *testing.T) {
	o := fromWhoami([]byte(`{"session_id":"s"}`), "my-mac", "block:env")
	if o.Host != "my-mac" || o.Block != "block:env" {
		t.Fatalf("origin=%+v", o)
	}
	o = fromWhoami([]byte(`not json`), "my-mac", "block:env")
	if o.Host != "my-mac" || o.Block != "block:env" {
		t.Fatalf("origin=%+v", o)
	}
}
