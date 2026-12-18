{
  description = "Contextual activity screening for Akasha Cortex";

  inputs = {
    nixpkgs.url = "https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz";
    nix-github-release = {
      url = "github:lambdalisue/nix-github-release/v0.1.3";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      nix-github-release,
    }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems f;
      pkgsFor = system: nixpkgs.legacyPackages.${system};
      goFor =
        pkgs:
        if pkgs.go.version == "1.27.5" then
          pkgs.go
        else
          pkgs.go.overrideAttrs (_: {
            version = "1.27.5";
            src = pkgs.fetchurl {
              url = "https://go.dev/dl/go1.27.5.src.tar.gz";
              sha256 = "72b8bac669666b1a72706f0703babf8936f316183afd4cdc479adb2a59b34779";
            };
          });
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          buildGoModule = pkgs.buildGoModule.override { go = goFor pkgs; };
          version = nix-github-release.lib.version { inherit self; };
        in
        {
          default = buildGoModule {
            pname = "akasha-senses";
            inherit version;
            src = pkgs.lib.fileset.toSource {
              root = ./.;
              fileset = pkgs.lib.fileset.unions [
                ./go.mod
                ./main.go
                ./internal
              ];
            };
            vendorHash = null;
            subPackages = [ "." ];
            env.CGO_ENABLED = "1";
            nativeBuildInputs = [ pkgs.pkg-config ];
            buildInputs = [ pkgs.sqlite ];
            ldflags = [
              "-s"
              "-w"
              "-X github.com/akasha-app/akasha-senses/internal/app.Version=${version}"
            ];
            doCheck = false;
            meta = {
              description = "Contextual activity screening for Akasha Cortex";
              homepage = "https://github.com/akasha-app/akasha-senses";
              license = pkgs.lib.licenses.mit;
              mainProgram = "akasha-senses";
              platforms = systems;
            };
          };
        }
      );
      devShells = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
        in
        {
          default = pkgs.mkShell {
            packages = [
              (goFor pkgs)
              pkgs.just
              pkgs.nixfmt
              pkgs.pkg-config
              pkgs.sqlite
              # Preserve the existing local evaluation and test tooling.
              pkgs.python3
              # Packaging scripts are independent of a Python installation.
              pkgs.perl
              pkgs.deno
              pkgs.actionlint
              pkgs.gnutar
              pkgs.gzip
            ]
            ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.binutils ];
            buildInputs = [
              pkgs.sqlite
            ]
            ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isDarwin [ pkgs.libiconv ];
            CGO_ENABLED = "1";
            PYTHONDONTWRITEBYTECODE = "1";
            SENSES_RELEASE_CC =
              if pkgs.stdenv.hostPlatform.isLinux then
                "${pkgs.pkgsStatic.stdenv.cc}/bin/${pkgs.pkgsStatic.stdenv.cc.targetPrefix}cc"
              else
                "${pkgs.llvmPackages.clang-unwrapped}/bin/clang";
            SENSES_RELEASE_CFLAGS =
              if pkgs.stdenv.hostPlatform.isLinux then "-I${pkgs.pkgsStatic.sqlite.dev}/include" else "";
            SENSES_RELEASE_LDFLAGS =
              if pkgs.stdenv.hostPlatform.isLinux then
                "-L${pkgs.pkgsStatic.sqlite.out}/lib -lsqlite3 -lm -ldl -lpthread"
              else
                "-lsqlite3";
            SENSES_RELEASE_STATIC = if pkgs.stdenv.hostPlatform.isLinux then "1" else "0";
          };
        }
      );
      formatter = forAllSystems (system: (pkgsFor system).nixfmt);
    };
}
