{ stdenvNoCC, fetchurl }:
let
  version = "0.27.0";
  assets = {
    aarch64-darwin = {
      platform = "darwin_arm64";
      sha256 = "f138ee8c4d4757a8977dd07a1ae39bda01ada0b89cfb0deb8a21741f300fe47b";
    };
    aarch64-linux = {
      platform = "linux_arm64";
      sha256 = "322d20a576b99d0aeb5c29710e61751284386f56ba967ee4494d854dcb8e6e42";
    };
    x86_64-linux = {
      platform = "linux_amd64";
      sha256 = "4d7fc5e330219d8e7fe77c9128579ff9ba45f738071008277e23f0bb36b35060";
    };
  };
  asset = assets.${stdenvNoCC.hostPlatform.system};
in
stdenvNoCC.mkDerivation {
  pname = "panepals-prebuilt";
  inherit version;
  src = fetchurl {
    url = "https://github.com/i9wa4/tmux-panepals/releases/download/v${version}/panepals_${version}_${asset.platform}.tar.gz";
    inherit (asset) sha256;
  };
  sourceRoot = ".";
  dontBuild = true;
  installPhase = ''
    install -Dm755 panepals "$out/bin/panepals"
  '';
  meta.mainProgram = "panepals";
}
