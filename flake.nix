{
  description = "PanePals - Pen pals for AI agents in tmux";

  nixConfig = {
    extra-substituters = [
      "https://nix-community.cachix.org"
      "https://cache.numtide.com"
    ];
    extra-trusted-public-keys = [
      "nix-community.cachix.org-1:mB9FSh9qf2dCimDSUo8Zy7bkq5CX+/rkCWyvRCYg3Fs="
      "niks3.numtide.com-1:DTx8wZduET09hRmMtKdQDxNNthLQETkc/yaX7M4qK0g="
    ];
  };

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-parts.url = "github:hercules-ci/flake-parts";
    git-hooks = {
      url = "github:cachix/git-hooks.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    treefmt-nix = {
      url = "github:numtide/treefmt-nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    nix-overlay = {
      url = "github:i9wa4/nix-overlay";
      inputs = {
        nixpkgs.follows = "nixpkgs";
        flake-parts.follows = "flake-parts";
        git-hooks.follows = "git-hooks";
        treefmt-nix.follows = "treefmt-nix";
      };
    };
  };

  outputs =
    inputs@{
      self,
      flake-parts,
      ...
    }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = [
        "aarch64-darwin"
        "x86_64-linux"
        "aarch64-linux"
      ];

      imports = [
        inputs.git-hooks.flakeModule
        inputs.treefmt-nix.flakeModule
      ];

      perSystem =
        {
          config,
          pkgs,
          system,
          ...
        }:
        let
          ghWorkflowFiles = "^\\.github/workflows/.*\\.(yml|yaml)$";
          heartbeatCustodyTests = "TestSlackNativeArchiveToWebhookRoundTrip|TestCollectHeartbeatMixedOutcomesAndCredentialBoundary|TestHeartbeatCommandRejectsAmbiguousShebangsBeforeLaunch|TestHeartbeatCommandCustodyChecksLookupAndInterpreter|TestReadHeartbeatTrustedSnapshotAndCase";
          # Fixture checks need the binary, but not the package's test result.
          # Build it independently so those checks can run alongside the full
          # checked package in checks.notification.
          fixtureBinary = config.packages.default.overrideAttrs (_: {
            doCheck = false;
          });
          resurrect = pkgs.fetchFromGitHub {
            owner = "tmux-plugins";
            repo = "tmux-resurrect";
            rev = "cff343cf9e81983d3da0c8562b01616f12e8d548";
            hash = "sha256-FcSjYyWjXM1B+WmiK2bqUNJYtH7sJBUsY2IjSur5TjY=";
          };
          tools = inputs.nix-overlay.packages.${system};
          inherit (tools) waza;
          actionsLock = pkgs.callPackage ./nix/packages/gh-actions-lock.nix { };
          triggerPython = pkgs.python3.withPackages (ps: [ ps.pyyaml ]);
          triggerSource = pkgs.lib.fileset.toSource {
            root = ./.;
            fileset = pkgs.lib.fileset.unions [
              ./skills
              ./scripts/validation/validate-skill-triggers.py
              ./scripts/validation/test-skill-triggers.py
            ];
          };
          skillTriggerCheck = pkgs.writeShellApplication {
            name = "skill-trigger-check";
            runtimeInputs = [
              triggerPython
              waza
            ];
            text = ''
              exec python3 ${./scripts/validation/validate-skill-triggers.py} \
                --root "$PWD" --waza ${waza}/bin/waza "$@"
            '';
          };
          recursiveSource = pkgs.lib.fileset.toSource {
            root = ./.;
            fileset = pkgs.lib.fileset.unions [
              ./scripts/validation
              ./config/PANEPALS.md
              ./internal/workspace/notification.go
              ./testdata
              ./help
              ./skills
            ];
          };
          recursiveSmoke = pkgs.writeShellApplication {
            name = "recursive-smoke";
            runtimeInputs = [
              pkgs.python3
              pkgs.bash
              pkgs.tmux
              pkgs.git
              pkgs.coreutils
            ];
            text = ''
              exec python3 ${recursiveSource}/scripts/validation/recursive-smoke.py \
                --postman ${fixtureBinary}/bin/panepals "$@"
            '';
          };
          commonDevPackages =
            with pkgs;
            [
              gh
              go_1_27
              rumdl
              vale
              harper
            ]
            ++ [
              waza
              triggerPython
              tools.markdown-formatter
            ];
          goDevPackages = with pkgs; [
            gopls
            golangci-lint
            go-tools
          ];
          ciPackages = with pkgs; [
            gitleaks
            golangci-lint
            govulncheck
          ];
          cdPackages = with pkgs; [
            goreleaser
          ];
          markdownFormatter = "${tools.markdown-formatter}/bin/mdfmt";
          skillMetadataCheck = "${pkgs.coreutils}/bin/env PATH=${
            pkgs.lib.makeBinPath [
              pkgs.gawk
              pkgs.coreutils
              pkgs.findutils
              pkgs.gnugrep
            ]
          } ${pkgs.bash}/bin/bash scripts/validation/validate-skill-metadata.sh";
          skillWazaCheck = pkgs.writeShellScript "skill-waza-check" ''
            export WAZA_BIN=${waza}/bin/waza
            export JQ_BIN=${pkgs.jq}/bin/jq
            if [ -n "''${NIX_BUILD_TOP:-}" ]; then
              export SKILL_WAZA_CHECK_LINKS=0
            fi
            exec ${pkgs.bash}/bin/bash scripts/validation/validate-skill-waza.sh "$@"
          '';
          rumdlConfig = pkgs.writeText "rumdl.toml" ''
            disable = ["MD041"]

            [MD013]
            code-blocks = false
            headings = false
            reflow = true
          '';
          zizmorConfig = pkgs.writeText "zizmor.yml" ''
            rules:
              cache-poisoning:
                ignore:
                  - release.yml
          '';
          version =
            if (builtins.hasAttr "ref" self && builtins.match "v[0-9]+\\.[0-9]+\\.[0-9]+" self.ref != null) then
              self.ref
            else if (builtins.hasAttr "shortRev" self) then
              "git-${self.shortRev}"
            else
              "dev";
          commit = if (builtins.hasAttr "rev" self) then (builtins.substring 0 7 self.rev) else "unknown";
        in
        {
          apps = {
            recursive-smoke = {
              type = "app";
              program = "${recursiveSmoke}/bin/recursive-smoke";
              meta.description = "Verify recursive mail with isolated deterministic terminal teams.";
            };
            skill-trigger-check = {
              type = "app";
              program = "${skillTriggerCheck}/bin/skill-trigger-check";
              meta.description = "Validate and run all offline mock skill-trigger suites.";
            };
            notification-smoke = {
              type = "app";
              program = "${
                pkgs.writeShellApplication {
                  name = "notification-smoke";
                  runtimeInputs = [
                    pkgs.bash
                    pkgs.python3
                    pkgs.tmux
                  ];
                  text = ''
                    exec python3 ${./scripts/validation}/notification-smoke.py \
                      --postman ${config.packages.default}/bin/panepals \
                      "$@"
                  '';
                }
              }/bin/notification-smoke";
              meta.description = "Test generic tmux input notifications with deterministic terminal agents.";
            };

            update = {
              type = "app";
              program = "${pkgs.writeShellScriptBin "update" ''
                set -euo pipefail
                exec ${pkgs.nix}/bin/nix flake update "$@"
              ''}/bin/update";
              meta.description = "Update flake inputs.";
            };

            check = {
              type = "app";
              program = "${pkgs.writeShellScriptBin "check" ''
                set -euo pipefail
                exec ${pkgs.nix}/bin/nix flake check --print-build-logs "$@"
              ''}/bin/check";
              meta.description = "Run the flake checks.";
            };

            skill-check = {
              type = "app";
              program = "${pkgs.writeShellScriptBin "skill-check" ''
                set -euo pipefail
                ${skillMetadataCheck} skills
                ${skillWazaCheck} skills/*/SKILL.md
                exec ${pkgs.gh}/bin/gh skill publish skills --dry-run "$@"
              ''}/bin/skill-check";
              meta.description = "Validate agent skill metadata and publish packaging without publishing.";
            };

            skill-publish = {
              type = "app";
              program = "${pkgs.writeShellScriptBin "skill-publish" ''
                set -euo pipefail
                exec ${pkgs.gh}/bin/gh skill publish skills "$@"
              ''}/bin/skill-publish";
              meta.description = "Publish agent skills with GitHub CLI.";
            };
          };

          # nix build
          packages = {
            inherit waza;
            gh-actions-lock = actionsLock;
            default = (pkgs.buildGoModule.override { go = pkgs.go_1_27; }) {
              pname = "panepals";
              env.GOTOOLCHAIN = "local";
              subPackages = [ "cmd/panepals" ];
              inherit version;
              src = ./.;
              vendorHash = null;
              nativeCheckInputs = [
                pkgs.tmux
                pkgs.bash
                pkgs.zsh
                pkgs.direnv
                pkgs.python3
              ];
              # The app package includes bounded real-tmux matrices that can
              # approach Go's default ten-minute test deadline on macOS.
              checkFlags = [
                "-timeout=15m"
                "-v"
              ];
              # subPackages limits the default check to the command. Exercise
              # recipient and launch behavior in the internal packages.
              postCheck = ''
                # The required Linux package job runs the custody fixtures on the host.
                # The broad Launch selector also matches a custody test, so skip exact names.
                go test -count=1 -v -timeout=15m ${pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux "-skip '^(${heartbeatCustodyTests})$'"} \
                  -run 'Recipient(Context|Layout|Markdown|Policy)|ArchiveContext|LegacyContext|HistoricalGuidanceArchive|OpaqueBody|BodyFile|LegacySendNotice|ExecutionContext|ConfiguredFooter|Launch|BuiltinDevStarts|BuiltinSourceIsPortable|Skill|InstalledHelp|WorkspacePop|ConfiguredApprovalNative|PresetChildDirectory|BuiltinPresetsInInvokingSession|ManualPaneRoles|PaneOptionAndNumeric|FirstRoleBindings|StatusKeepsDisplay|TmuxSnapshot|WorkspaceTopologyPathXDG|WorkspaceSourceFallback|Readable|WorkspaceNamesCannotCollide|OwnershipFailsClosed|MailSurvivesServerRestart|TmuxOwnership|TmuxUnknownServer|NamedPeerAmbiguity|DirectoryInterfacesVerify|DirectoryRouteCLI|ServerRefreshCadence|ServerRefreshPreservesLegacyHistory|SessionCaptureNativeHistory|WorkspaceCaptureFailure|^(${heartbeatCustodyTests}|TestHeartbeatRecoversTerminalMarkerBeforeRemovingCapture|TestAutomaticTeamConfigFilenameCase)$' \
                  ./internal/config ./internal/cli ./internal/workspace ./internal/app ./internal/adapter
              '';
              ldflags = [
                "-s"
                "-w"
                "-X github.com/i9wa4/tmux-panepals/internal/version.Version=${version}"
                "-X github.com/i9wa4/tmux-panepals/internal/version.Commit=${commit}"
              ];
            };
          };

          # nix develop
          checks = {
            notification = config.packages.default;
            recursive-teams = pkgs.runCommand "recursive-teams" { nativeBuildInputs = [ pkgs.python3 ]; } ''
              export HOME="$TMPDIR/home"
              mkdir -p "$HOME"
              python3 ${recursiveSource}/scripts/validation/test-recursive-configuration.py
              python3 ${recursiveSource}/scripts/validation/test-notice-evidence.py
              python3 ${recursiveSource}/scripts/validation/test-recursive-failure-evidence.py ${recursiveSmoke}/bin/recursive-smoke ${pkgs.tmux}/bin/tmux
              ${recursiveSmoke}/bin/recursive-smoke --output "$TMPDIR/results.json"
              ${recursiveSmoke}/bin/recursive-smoke --builtin --case root --output "$TMPDIR/builtin.json"
              ${recursiveSmoke}/bin/recursive-smoke --builtin --case root --launch env-a --output "$TMPDIR/builtin-env-a.json"
              ${recursiveSmoke}/bin/recursive-smoke --builtin --case root --launch env-b --output "$TMPDIR/builtin-env-b.json"
              mkdir -p "$out"
              cp "$TMPDIR/results.json" "$out/results.json"
              cp "$TMPDIR/builtin.json" "$out/builtin.json"
              cp "$TMPDIR/builtin-env-a.json" "$out/builtin-env-a.json"
              cp "$TMPDIR/builtin-env-b.json" "$out/builtin-env-b.json"
            '';
            retired-task-artifacts = pkgs.runCommand "retired-task-artifacts" { } ''
              if test -e ${./.}/.task-artifacts; then
                echo 'Retired task artifacts must not be tracked; see docs/validation/740-retired-task-artifacts.md' >&2
                exit 1
              fi
              touch "$out"
            '';
            resurrect-roles =
              pkgs.runCommand "resurrect-roles"
                {
                  nativeBuildInputs = [
                    fixtureBinary
                    pkgs.bash
                    pkgs.tmux
                    pkgs.jq
                    pkgs.inetutils
                  ]
                  ++ pkgs.lib.optional pkgs.stdenv.isLinux pkgs.procps;
                }
                ''
                  cp -R ${resurrect} "$TMPDIR/plugin"
                  chmod -R u+w "$TMPDIR/plugin"
                  patchShebangs "$TMPDIR/plugin"
                  bash ${./scripts/validation/resurrect-roles.sh} "$TMPDIR/plugin" ${./README.md}
                  touch "$out"
                '';
            status-benchmark =
              pkgs.runCommand "status-benchmark"
                {
                  nativeBuildInputs = [
                    pkgs.python3
                    pkgs.tmux
                  ];
                }
                ''
                  export HOME="$TMPDIR/home"
                  mkdir -p "$HOME" "$out"
                  PANEPALS_INVOCATION_DIAGNOSTICS=1 python3 ${./scripts/validation}/benchmark-invocations.py \
                    --candidate ${fixtureBinary}/bin/panepals \
                    --samples 3 --history 10 --concurrency 4 > "$out/results.json"
                  python3 - "$out/results.json" <<'PYTHON'
                  import json, sys
                  result = json.load(open(sys.argv[1]))["candidate"]
                  assert result["supports_refresh"] and result["log_files"] > 0 and result["incomplete_logs"] == 0
                  assert result["raw_capture_files"] == 0 and result["raw_capture_bytes"] == 0
                  print(json.dumps(result, indent=2))
                  PYTHON
                '';
            skill-triggers =
              pkgs.runCommand "skill-triggers"
                {
                  nativeBuildInputs = [
                    triggerPython
                    waza
                  ];
                }
                ''
                  export HOME="$TMPDIR/home"
                  mkdir -p "$HOME"
                  export WAZA_BIN=${waza}/bin/waza
                  python3 ${triggerSource}/scripts/validation/test-skill-triggers.py
                  python3 ${triggerSource}/scripts/validation/validate-skill-triggers.py --root ${triggerSource}
                  touch "$out"
                '';
          };
          devShells = {
            default = pkgs.mkShell {
              GOTOOLCHAIN = "local";
              buildInputs = commonDevPackages ++ goDevPackages;
              shellHook = ''
                ${config.pre-commit.installationScript}
              '';
            };
            ci = pkgs.mkShell {
              GOTOOLCHAIN = "local";
              buildInputs = commonDevPackages ++ ciPackages;
            };
            cd = pkgs.mkShell {
              GOTOOLCHAIN = "local";
              buildInputs = commonDevPackages ++ cdPackages;
            };
          };

          # nix fmt
          treefmt = {
            projectRootFile = "flake.nix";
            programs = {
              # Nix
              nixfmt.enable = true;
              # Shell
              shfmt = {
                enable = true;
                indent_size = 2;
              };
              # Go
              gofumpt.enable = true;
            };
            settings = {
              formatter = {
                # Markdown
                rumdl = {
                  command = "${pkgs.rumdl}/bin/rumdl";
                  options = [
                    "fmt"
                    "--config"
                    "${rumdlConfig}"
                  ];
                  includes = [ "*.md" ];
                };
                # JSON
                jq = {
                  command = "${pkgs.jq}/bin/jq";
                  options = [ "." ];
                  includes = [ "*.json" ];
                };
              };
              global.excludes = [
                ".direnv"
                ".git"
                "*.lock"
                "vendor/**"
              ];
            };
          };

          # nix flake check (pre-commit hooks)
          pre-commit = {
            check.enable = true;
            settings = {
              excludes = [ "^vendor/" ];
              package = pkgs.pre-commit;
              hooks = {
                # === General file checks ===
                end-of-file-fixer.enable = true;
                trim-trailing-whitespace.enable = true;
                check-added-large-files.enable = true;
                detect-private-keys.enable = true;
                check-merge-conflicts.enable = true;
                check-json.enable = true;
                check-yaml.enable = true;

                # === Secrets detection ===
                gitleaks = {
                  enable = true;
                  pass_filenames = false;
                };

                # === GitHub Actions linters ===
                actionlint.enable = true;

                actions-lock = {
                  enable = true;
                  entry = "${pkgs.writeShellScript "actions-lock-verify-local" ''
                    export GH_ACTIONS_LOCK_REPO_ROOT="$PWD"
                    exec ${actionsLock}/bin/gh-actions-lock --verify-local
                  ''}";
                  files = "^\\.github/workflows/(.*\\.(yml|yaml)|actions\\.lock)$";
                  pass_filenames = false;
                };

                ghalint = {
                  enable = true;
                  entry = "${pkgs.ghalint}/bin/ghalint run";
                  files = ghWorkflowFiles;
                };

                pinact = {
                  enable = true;
                  entry = "${pkgs.pinact}/bin/pinact run";
                  files = ghWorkflowFiles;
                };

                zizmor = {
                  enable = true;
                  entry = "${pkgs.zizmor}/bin/zizmor --config ${zizmorConfig}";
                  files = ghWorkflowFiles;
                };

                # === Nix linter ===
                statix = {
                  enable = true;
                  entry = "${pkgs.bash}/bin/bash -c '${pkgs.statix}/bin/statix check flake.nix'";
                  pass_filenames = false;
                };
                deadnix.enable = true;

                # === Markdown linter ===
                rumdl-check = {
                  enable = true;
                  entry = "${pkgs.rumdl}/bin/rumdl check --config ${rumdlConfig}";
                  types = [ "markdown" ];
                };
                # Apply markdown-formatter uniformly to repository Markdown.
                # Generated hook config is ignored output and not a policy surface.
                markdown-formatter = {
                  enable = true;
                  name = "markdown-formatter (all tracked markdown)";
                  entry = "${markdownFormatter} --write";
                  types = [ "markdown" ];
                };

                # === Agent skills ===
                skill-metadata = {
                  enable = true;
                  name = "validate agent skill metadata";
                  entry = "${pkgs.bash}/bin/bash -c '${skillMetadataCheck} skills'";
                  files = "^(skills)/[^/]+/SKILL\\.md$";
                  pass_filenames = false;
                };
                skill-waza = {
                  enable = true;
                  name = "Waza skill readiness";
                  entry = "${skillWazaCheck}";
                  files = "^(skills/)";
                  require_serial = true;
                };
                skill-triggers = {
                  enable = true;
                  name = "deterministic skill triggers";
                  entry = "${skillTriggerCheck}/bin/skill-trigger-check";
                  files = "^(skills/|scripts/validation/(validate|test)-skill-triggers\\.py$)";
                  pass_filenames = false;
                  require_serial = true;
                };

                # === Shell ===
                shellcheck.enable = true;

                # === Unified formatter ===
                # Skip in sandbox (treefmt-nix already runs treefmt-check separately)
                treefmt = {
                  enable = true;
                  entry = "${pkgs.bash}/bin/bash -c 'test -n \"$NIX_BUILD_TOP\" || ${pkgs.nix}/bin/nix fmt'";
                  pass_filenames = false;
                  always_run = true;
                };

                # === Language-specific linters ===
                # Go
                govet = {
                  enable = true;
                  entry = "${pkgs.bash}/bin/bash -c 'test -n \"$NIX_BUILD_TOP\" || GOTOOLCHAIN=local ${pkgs.go_1_27}/bin/go vet ./...'";
                  pass_filenames = false;
                  types = [ "go" ];
                };
              };
            };
          };
        };
    };
}
