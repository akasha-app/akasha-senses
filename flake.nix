{
  description = "Change feed of personal sources for agents using Akasha";

  # CI pushes main's builds here. Nix asks before trusting a flake's
  # substituter, so this offers the cache rather than imposing it.
  nixConfig = {
    extra-substituters = [ "https://akasha-senses.cachix.org" ];
    extra-trusted-public-keys = [
      "akasha-senses.cachix.org-1:Zo33xnKJ5lGFK7T1G0hn18CBRggnUpt2IlQBnG5qLNA="
    ];
  };

  inputs = {
    nixpkgs.url = "https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz";
    rust-overlay = {
      url = "git+https://github.com/oxalica/rust-overlay?shallow=1";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    crane.url = "github:ipetkov/crane";
    nix-github-release = {
      url = "github:lambdalisue/nix-github-release/v0.1.3";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      rust-overlay,
      crane,
      nix-github-release,
      ...
    }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems f;
      pkgsFor =
        system:
        import nixpkgs {
          inherit system;
          overlays = [ (import rust-overlay) ];
        };
      rustFor = pkgs: pkgs.rust-bin.fromRustupToolchainFile ./rust-toolchain.toml;
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          inherit (pkgs) lib;
          craneLib = (crane.mkLib pkgs).overrideToolchain rustFor;
          # The tag this flake was fetched at, from VERSION; see
          # github:lambdalisue/nix-github-release.
          version = nix-github-release.lib.version { inherit self; };
          build = {
            pname = "akasha-senses";
            # Cargo.toml's placeholder, so the dependency layer stays cached
            # across releases; the package itself is stamped with the version.
            version = "0.0.0";
            src = lib.fileset.toSource {
              root = ./.;
              fileset = lib.fileset.unions [
                ./Cargo.toml
                ./Cargo.lock
                ./src
                ./skills
              ];
            };
            cargoExtraArgs = "--locked --bin akasha-senses";
            strictDeps = true;
            buildInputs = lib.optionals pkgs.stdenv.hostPlatform.isDarwin [ pkgs.libiconv ];
            # The tests run in CI and with `just test`.
            doCheck = false;
          };
        in
        {
          default = craneLib.buildPackage (
            nix-github-release.lib.stampCargo { inherit pkgs version; } (
              build
              // {
                cargoArtifacts = craneLib.buildDepsOnly build;
                meta = {
                  description = "Change feed of personal sources for agents using Akasha";
                  homepage = "https://github.com/akasha-app/akasha-senses";
                  license = lib.licenses.mit;
                  mainProgram = "akasha-senses";
                  platforms = systems;
                };
              }
            )
          );
        }
      );
      devShells = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          inherit (pkgs.stdenv.hostPlatform) isLinux isDarwin;
          # Linux releases are static, so they run on any distribution.
          releaseTarget =
            if isLinux then
              pkgs.pkgsStatic.stdenv.hostPlatform.rust.rustcTarget
            else
              pkgs.stdenv.hostPlatform.rust.rustcTarget;
        in
        {
          default = pkgs.mkShell {
            packages = [
              ((rustFor pkgs).override { targets = [ releaseTarget ]; })
              pkgs.just
              pkgs.nixfmt
              # Packaging scripts are independent of a Python installation.
              pkgs.perl
              pkgs.deno
              pkgs.actionlint
              pkgs.gnutar
              pkgs.gzip
            ]
            ++ pkgs.lib.optionals isLinux [ pkgs.binutils ]
            ++ pkgs.lib.optionals isDarwin [ pkgs.libiconv ];
            SENSES_RELEASE_TARGET = releaseTarget;
            SENSES_RELEASE_CC =
              if isLinux then
                "${pkgs.pkgsStatic.stdenv.cc}/bin/${pkgs.pkgsStatic.stdenv.cc.targetPrefix}cc"
              else
                "${pkgs.llvmPackages.clang-unwrapped}/bin/clang";
          };
        }
      );
      formatter = forAllSystems (system: (pkgsFor system).nixfmt);
    };
}
