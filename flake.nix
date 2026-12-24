{
  # RimArcho for Nix and NixOS (17 §5): archo (TUI, CLI and MCP) and rimarcho (the window,
  # GTK 3 and WebKitGTK 4.1 from nixpkgs), built from this checkout.
  #
  #   nix run github:ToumanLin/RimArcho              # the window
  #   nix run github:ToumanLin/RimArcho#archo        # the TUI; `-- <command>` for one command
  #   nix profile install github:ToumanLin/RimArcho  # both, on PATH
  #
  # Archo Monitor is not in this package (it is built on Windows with the .NET SDK);
  # RIMARCHO_MONITOR names a folder holding one. RimArcho does not update itself here: it says
  # to update through Nix. vendorHash changes when go.sum does: build once with
  # lib.fakeHash and take the hash Nix prints.
  description = "RimArcho: a RimWorld launcher and Mod manager";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      lib = nixpkgs.lib;
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = f: lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});

      # The newest release in CHANGELOG.md with this commit as build metadata: a Nix build is
      # that release or newer, never a release itself. CHANGELOG.md is where every release's
      # version is written first: a release commit renames "## Unreleased" to it, and
      # publish-github.ps1 refuses a version that is not its newest heading, so a flake at a
      # release commit says that release; between releases it says the last one (17 §5).
      # The pattern takes the headings archlint's changelog check accepts, prereleases
      # included (archlint.TestArchFlakeVersionFromChangelog).
      released = lib.head (lib.concatMap
        (l: let m = builtins.match "## ([0-9]+\\.[0-9]+\\.[0-9]+(-[0-9A-Za-z.-]+)?)( .*)?" l; in if m == null then [ ] else [ (lib.head m) ])
        (lib.splitString "\n" (builtins.readFile ./CHANGELOG.md)));
      rev = self.rev or self.dirtyRev or "unknown";
      commit = builtins.substring 0 12 rev;
      version = "${released}+nix.${builtins.substring 0 7 rev}";
      date = let d = self.lastModifiedDate or "19700101000000"; in
        "${builtins.substring 0 4 d}-${builtins.substring 4 2 d}-${builtins.substring 6 2 d}";

      mkRimarcho = pkgs:
        let
          # go.mod asks for Go 1.27.2; nixpkgs' default go once it is that new.
          go = if lib.versionAtLeast pkgs.go.version "1.27.2" then pkgs.go else pkgs.go_1_27;
          buildGoModule = pkgs.buildGoModule.override { inherit go; };
        in
        buildGoModule {
          pname = "rimarcho";
          inherit version;
          src = lib.cleanSourceWith {
            src = ./.;
            # Only what the programs are built from.
            filter = path: type:
              let rel = lib.removePrefix (toString ./. + "/") (toString path); in
              !(lib.hasPrefix "spikes" rel || lib.hasPrefix "UserGuide" rel || lib.hasPrefix "docs" rel
                || lib.hasPrefix "feedback-relay" rel || lib.hasPrefix "monitor" rel || lib.hasSuffix ".nix" rel
                || rel == "flake.lock");
          };
          # Goes with go.sum 048f8e76616a13524f257fadac4463846741c9d86e367fbed8b7fe2153629104 (archlint.TestArchNixVendorHash).
          vendorHash = "sha256-FS6TN4rO5bzc8GzbVVkAA4Rp8Mp5U983rsILpMpYUGg=";

          nativeBuildInputs = with pkgs; [ pkg-config wrapGAppsHook3 makeWrapper ];
          buildInputs = with pkgs; [ gtk3 webkitgtk_4_1 glib-networking gsettings-desktop-schemas librsvg ];
          # Both programs are wrapped by hand below, so their files keep their own names.
          dontWrapGApps = true;
          # The tests run in CI on every push (17 §4); they need no Nix of their own.
          doCheck = false;

          buildPhase = ''
            runHook preBuild
            pkg=github.com/ToumanLin/RimArcho/internal/buildinfo
            flags="-s -w -X $pkg.Version=${version} -X $pkg.Commit=${commit} -X $pkg.Date=${date}"
            CGO_ENABLED=0 go build -trimpath -o archo -ldflags "$flags" ./cmd/archo
            CGO_ENABLED=1 go build -trimpath -tags gtk3 -o rimarcho -ldflags "$flags -X $pkg.GUI=1" ./cmd/archo
            go run ./scripts/appimage -version dev -appdir share -apprun share/AppRun
            runHook postBuild
          '';

          # The programs live in libexec/rimarcho under their own names (RimArcho finds its
          # processes, archo and the window by file name), with the install-kind marker "nix"
          # beside them; bin/ holds wrappers that give both GTK's schemas, GIO modules (TLS)
          # and pixbuf loaders, so `archo gui` hands the window a working environment too.
          installPhase = ''
            runHook preInstall
            install -Dm755 archo rimarcho -t $out/libexec/rimarcho
            echo nix > $out/libexec/rimarcho/archo-install-kind
            install -Dm644 share/usr/share/applications/rimarcho.desktop $out/share/applications/rimarcho.desktop
            sed -i '/^X-AppImage-Version=/d' $out/share/applications/rimarcho.desktop
            install -Dm644 share/usr/share/icons/hicolor/256x256/apps/rimarcho.png -t $out/share/icons/hicolor/256x256/apps
            install -Dm644 LICENSE README.md -t $out/share/doc/rimarcho
            runHook postInstall
          '';
          postFixup = ''
            for p in rimarcho archo; do
              makeWrapper $out/libexec/rimarcho/$p $out/bin/$p "''${gappsWrapperArgs[@]}"
            done
          '';

          meta = {
            description = "RimWorld launcher and Mod manager";
            homepage = "https://github.com/ToumanLin/RimArcho";
            license = lib.licenses.mit;
            mainProgram = "rimarcho";
            platforms = systems;
          };
        };
    in
    {
      packages = forAll (pkgs: rec {
        default = mkRimarcho pkgs;
        rimarcho = default;
      });
      apps = forAll (pkgs:
        let p = self.packages.${pkgs.stdenv.hostPlatform.system}.default; in {
          default = { type = "app"; program = "${p}/bin/rimarcho"; };
          rimarcho = { type = "app"; program = "${p}/bin/rimarcho"; };
          archo = { type = "app"; program = "${p}/bin/archo"; };
        });
    };
}
