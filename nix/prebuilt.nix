{ stdenvNoCC, fetchurl }:
let
  release = builtins.fromJSON (builtins.readFile ./prebuilt-release.json);
  inherit (release) version;
  asset = release.assets.${stdenvNoCC.hostPlatform.system};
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
