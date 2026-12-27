package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

// Confirm the current stable rollback target before exposing an opt-in build.
// Verify both the deployed feed and the bytes anonymously, not just Steam's receipt.
func delivery(args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch args[1] {
	case "check-feed", "check-base":
		if len(args) != 5 {
			panic("check-feed VERSION DIGEST SIZE")
		}
		pub, e := hex.DecodeString(releasefeed.PublicKey)
		check(e)
		product, endpoint := releasefeed.Product, "https://feedback.zixianz.com/releases/windows-amd64-stable.json"
		if args[1] == "check-feed" && selfupdate.NetworkBuild(args[2]) {
			product, endpoint = releasefeed.Preview, releasefeed.PreviewOrigin+"/network.json"
		}
		r, e := releasefeed.ReadFor(context.Background(), endpoint, ed25519.PublicKey(pub), nil, product)
		check(e)
		if args[1] == "check-base" {
			if selfupdate.NetworkBase(args[2]) != r.Version || selfupdate.Newer(r.Version, "1.3.3") {
				panic("wrong rollback base")
			}
			verifyPackage("stable", steamboot.Client, r.Digest)
		} else if r.Version != args[2] || r.Digest != args[3] || fmt.Sprint(r.Size) != args[4] {
			panic("live feed mismatch")
		}
		return true
	case "check-package":
		if len(args) != 5 {
			panic("check-package CHANNEL KIND DIGEST")
		}
		id := uint64(steamboot.Client)
		if args[3] == "rsc" {
			id = steamboot.RSC
		} else if args[3] != "client" {
			panic("unexpected package")
		}
		if args[2] == "beta-steam" {
			id = steamboot.BetaClient
			if args[3] == "rsc" {
				id = steamboot.BetaRSC
			}
		}
		verifyPackage(args[2], id, args[4])
		return true
	}
	return false
}

func verifyPackage(channel string, id uint64, digest string) {
	root, e := os.MkdirTemp("", "verify-package-")
	check(e)
	defer os.RemoveAll(root)
	dst := filepath.Join(root, "verified.bin")
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	if channel == "network" {
		check(releasefeed.Download(ctx, nil, dst, digest, 0))
	} else {
		check(steamboot.Fetch(ctx, id, dst, digest))
	}
}
