{
  description = "LightDM Elephant Greeter - Premium Go-native display manager greeter";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    sharabha-gtk.url = "github:Sanatana-Linux/sharabha-gtk-theme";
  };

  outputs = {
    self,
    nixpkgs,
    sharabha-gtk,
  }: let
    supportedSystems = ["x86_64-linux" "aarch64-linux"];
    forEachSystem = f:
      nixpkgs.lib.genAttrs supportedSystems (system:
        f (import nixpkgs {
          inherit system;
          config = {allowUnfree = true;};
        }));
  in {
    packages = forEachSystem (pkgs: {
      default = pkgs.callPackage ./default.nix {};
    });

    devShells = forEachSystem (pkgs: {
      default = pkgs.mkShell {
        name = "lightdm-greeter-ganapati-dev";

        nativeBuildInputs = with pkgs; [
          go
          gopls
          pkg-config
          golangci-lint
        ];

        buildInputs = with pkgs; [
          # X11 development libraries
          libX11
          libXcursor
          libXrandr
          libXinerama
          libXi
          libXxf86vm
          libxcb

          # Wayland development libraries
          wayland
          wayland-protocols
          libxkbcommon

          # Graphics drivers and libraries
          libGL
          vulkan-loader
          vulkan-headers

          # System services integration
          dbus
        ];

        # Set up runtime library search path so Vulkan and OpenGL renderers find drivers
        LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath (with pkgs; [
          libGL
          vulkan-loader
          libX11
          libXcursor
          libXrandr
          libXinerama
          libXi
          libxkbcommon
          wayland
        ]);

        shellHook = ''
          echo "=================================================="
          echo "   LightDM Elephant Greeter Dev Environment       "
          echo "=================================================="
          echo "  System dependencies loaded successfully."
          echo "  - To build: go build ./..."
          echo "=================================================="
        '';
      };
    });

    apps = forEachSystem (pkgs: {
      vm = {
        type = "app";
        program = "${self.nixosConfigurations.vm.config.system.build.vm}/bin/run-nixos-greeter-test-vm";
      };
    });

    nixosModules = {
      default = {
        config,
        lib,
        pkgs,
        ...
      }: let
        cfg = config.services.xserver.displayManager.lightdm.greeters.ganapati;
      in {
        options.services.xserver.displayManager.lightdm.greeters.ganapati = {
          enable = lib.mkEnableOption "LightDM Greeter Ganapati";

          wallpaper = lib.mkOption {
            type = lib.types.nullOr lib.types.path;
            default =
              config.stylix.image
                  or "${self.packages.${pkgs.stdenv.hostPlatform.system}.default}/share/lightdm-greeter-ganapati/wallpaper.png";
            defaultText = lib.literalMD "config.stylix.image, else the wallpaper bundled with the package";
            description = "Background wallpaper image. Inherits `config.stylix.image` when Stylix is enabled; otherwise falls back to the wallpaper shipped with the package. Set to null to render the solid theme background instead.";
          };

          themeName = lib.mkOption {
            type = lib.types.str;
            default = config.gtk.theme.name or "Adwaita-dark";
            defaultText = lib.literalMD "config.gtk.theme.name (if Stylix/GTK enabled)";
            description = "GTK theme name to apply (automatically inherits from Stylix).";
          };

          darkTheme = lib.mkOption {
            type = lib.types.bool;
            default =
              if config ? stylix && config.stylix ? polarity
              then config.stylix.polarity == "dark"
              else true;
            defaultText = lib.literalMD "config.stylix.polarity == 'dark' (if Stylix enabled)";
            description = "Whether to prefer dark theme mode.";
          };
        };

        config = lib.mkIf cfg.enable {
          services.xserver.displayManager.lightdm = {
            enable = true;

            # Select Ganapati as the active greeter. This overrides the
            # nixpkgs default (lightdm-gtk-greeter, enabled by default via
            # greeters.gtk.enable = true) — setting `greeter` directly beats
            # the gtk module's mkDefault, so lightdm.conf's greeter-session
            # resolves to us instead of the gtk-greeter.
            greeter = {
              name = "lightdm-greeter-ganapati";
              package = self.packages.${pkgs.stdenv.hostPlatform.system}.default.xgreeters;
            };
            greeters.gtk.enable = lib.mkForce false;
          };

          environment.systemPackages = [
            self.packages.${pkgs.stdenv.hostPlatform.system}.default
          ];

          environment.etc."lightdm/lightdm-greeter-ganapati.conf".text = ''
            [GTK]
            gtk-theme-name=${cfg.themeName}
            gtk-application-prefer-dark-theme=${
              if cfg.darkTheme
              then "true"
              else "false"
            }

            [Greeter]
            ${lib.optionalString (cfg.wallpaper != null) "background=${cfg.wallpaper}"}
          '';
        };
      };
    };

    nixosConfigurations = {
      vm = nixpkgs.lib.nixosSystem {
        system = "x86_64-linux";
        modules = [
          ({pkgs, ...}: {
            # NOTE: do NOT import qemu-vm.nix explicitly. `nixosSystem`
            # already pulls it in through `build-vm.nix`, which applies it
            # *inside* the `virtualisation.vmVariant` extension. Importing it
            # into the base config shadows `system.build.vm` (qemu-vm.nix
            # assigns it at normal priority, beating build-vm.nix's
            # `mkDefault`), which silently discards every vmVariant setting
            # (display, spice, serial, resolution) from the built VM.
            imports = [
              self.nixosModules.default
            ];

            system.stateVersion = "24.11";
            networking.hostName = "nixos-greeter-test";

            # Forward the systemd journal to the serial console so a graphical
            # greeter failure (X / LightDM / Gio GL-context) lands in the
            # -serial log file. The GTK window shows only a black screen when
            # the Gio greeter cannot obtain a GPU/GL context, and nothing about
            # that reaches ttyS0 without this.
            boot.kernelParams = ["console=ttyS0,115200" "systemd.journald.forward_to_console=1"];

            # Enable XServer and LightDM with our Greeter Ganapati package.
            # The module sets greeter.name/package, which overrides the
            # nixpkgs default gtk-greeter; no extraConfig greeter-session is
            # needed (and it would lose to the template's own line anyway).
            services.xserver = {
              enable = true;
              videoDrivers = ["modesetting"]; # Explicit virtualized graphics driver
              desktopManager.xterm.enable = true;
              displayManager.lightdm.enable = true;
            };

            # Disable QEMU VM default root autologin so LightDM can claim tty1 for the graphical greeter
            services.getty.autologinUser = pkgs.lib.mkForce null;

            # Increase LightDM boot timeout
            systemd.services.display-manager.serviceConfig.TimeoutStartSec = 120;

            # Install our greeter package on the system so LightDM finds the .desktop file
            environment.systemPackages = [
              self.packages.x86_64-linux.default
              # Install the host's GTK theme so the greeter can resolve and apply it
              sharabha-gtk.packages.${pkgs.stdenv.hostPlatform.system}.default
            ];

            # Match the host system's GTK theme. The wallpaper is left
            # unset on purpose so the VM exercises the package's bundled
            # default background.
            services.xserver.displayManager.lightdm.greeters.ganapati = {
              enable = true;
              themeName = "sharabha-gtk-theme";
            };

            # Test user accounts
            users.users.testuser = {
              isNormalUser = true;
              password = "testpassword";
              description = "Standard Test User";
              extraGroups = ["wheel"];
            };

            # QEMU graphics options with Spice server for virt-manager/virt-viewer
            virtualisation.vmVariant = {
              virtualisation.graphics = true;
              virtualisation.qemu.options = [
                # gtk opens a local clickable window on the host display.
                # Spice is deliberately omitted here: -display gtk,gl=on and
                # -spice fight over the GL context ("Display spice is
                # incompatible with the GL context"), and a local window needs
                # no spice server. Re-add spice only with a headless GL display
                # (e.g. -display egl-headless) if remote viewing is needed.
                # gl=off forces QEMU's software GL path. virtio-vga under
                # this VM cannot hand Gio a hardware GL context (black
                # window with gl=on), so render in software to get a
                # clickable greeter window on the host display.
                "-display gtk,gl=off"
                "-serial file:/tmp/opencode/greeter-serial.log"
              ];
              virtualisation.resolution = {
                x = 1024;
                y = 768;
              };
            };
          })
        ];
      };
    };
  };
}
