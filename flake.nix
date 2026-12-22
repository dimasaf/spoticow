{
  description = "Spoticow - Spotify playback and synced lyrics for terminal and SketchyBar";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "aarch64-darwin"
        "x86_64-darwin"
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs systems (
          system:
          f {
            pkgs = nixpkgs.legacyPackages.${system};
          }
        );

      darwinModule =
        {
          config,
          lib,
          pkgs,
          ...
        }:
        let
          cfg = config.services.spoticow;
          args = [
            (lib.getExe cfg.package)
            "--sketchybar"
            "--bar-item"
            cfg.barItem
            "--offset"
            cfg.offset
          ]
          ++ lib.optional cfg.desktop "--desktop";
        in
        {
          options.services.spoticow = {
            enable = lib.mkEnableOption "Spoticow SketchyBar background lyrics daemon";

            package = lib.mkOption {
              type = lib.types.package;
              default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
              description = "The spoticow package to use.";
            };

            installPackage = lib.mkOption {
              type = lib.types.bool;
              default = true;
              description = "Whether to add spoticow to environment.systemPackages when enabled.";
            };

            desktop = lib.mkOption {
              type = lib.types.bool;
              default = false;
              description = "Use the Spotify Desktop app instead of Spotify Web.";
            };

            barItem = lib.mkOption {
              type = lib.types.str;
              default = "spoticow";
              description = "SketchyBar item name to update.";
            };

            offset = lib.mkOption {
              type = lib.types.str;
              default = "-750ms";
              description = "Lyric timing offset passed to --offset (e.g. -800ms).";
            };

            logDir = lib.mkOption {
              type = lib.types.nullOr lib.types.str;
              default = null;
              description = "Optional private per-user directory for LaunchAgent stdout/stderr logs (avoid /tmp).";
            };
          };

          config = lib.mkIf cfg.enable {
            environment.systemPackages = lib.mkIf cfg.installPackage [ cfg.package ];

            launchd.user.agents.spoticow-sketchybar = {
              serviceConfig = {
                ProgramArguments = args;
                RunAtLoad = true;
                KeepAlive = true;
                LowPriorityBackgroundIO = true;
              }
              // lib.optionalAttrs (cfg.logDir != null) {
                StandardOutPath = "${cfg.logDir}/sketchybar.out.log";
                StandardErrorPath = "${cfg.logDir}/sketchybar.err.log";
              };
            };
          };
        };
    in
    {
      packages = forAllSystems (
        { pkgs }:
        let
          spoticow = pkgs.buildGoModule {
            pname = "spoticow";
            version = "0.1.0";
            src = self;
            vendorHash = "sha256-Z9u6NvFGOWAK8NpsC9rDmciEGxqzUA6gzqmXzjTKQes=";

            env.CGO_ENABLED = if pkgs.stdenv.hostPlatform.isDarwin then "1" else "0";

            meta = with pkgs.lib; {
              description = "Spotify playback and synced lyrics for terminal and SketchyBar";
              homepage = "https://github.com/dimasaf/spoticow";
              license = licenses.mit;
              mainProgram = "spoticow";
            };
          };
        in
        {
          default = spoticow;
          inherit spoticow;
        }
      );

      darwinModules = {
        default = darwinModule;
        spoticow = darwinModule;
      };

      devShells = forAllSystems (
        { pkgs }:
        {
          default = pkgs.mkShell {
            packages = with pkgs; [
              go
              gopls
              gotools
            ];
          };
        }
      );

      formatter = forAllSystems ({ pkgs }: pkgs.nixfmt-tree);
    };
}
