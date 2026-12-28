class ClaudeManageConfig < Formula
  desc "Review and distribute Claude Code policies"
  homepage "https://github.com/the-peretz/claude-manage-config"
  version "0.1.0-beta.2"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.2/cmc-darwin-arm64.zip"
      sha256 "43243a9c69fa627020fbefbc1cb242fc815460cde6e7e5dec7bda3c93c27bda1"
    end
    on_intel do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.2/cmc-darwin-amd64.zip"
      sha256 "ee9d2ce25db74019250ad1339a060be223dfce83d3e1d545d7803fb589faf971"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.2/cmc-linux-arm64.zip"
      sha256 "cdfeeb6f0206d092718df8eca8ddc2b638f6e82532e68f8cc4c57c6c2246126d"
    end
    on_intel do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.2/cmc-linux-amd64.zip"
      sha256 "ff53b5a8b26bea392e26f06f59610783bc949ffef5b5ba7e836e7355e150eb2c"
    end
  end

  def install
    bin.install "bin/cmc", "bin/agent" => "cmc-agent"
    libexec.install "bin/cmc-server", "web", "THIRD_PARTY_NOTICES.txt"
    (bin/"cmc-server").write_env_script libexec/"cmc-server", CMC_WEB: libexec/"web/dist"
  end
end
