class ClaudeManageConfig < Formula
  desc "Review and distribute Claude Code policies"
  homepage "https://github.com/the-peretz/claude-manage-config"
  version "0.1.0-beta.1"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/cmc-darwin-arm64.zip"
      sha256 "6d7da05d8beb26067b3a35c670cda2096c2e3d4f23be83ef37d3d28d98307f49"
    end
    on_intel do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/cmc-darwin-amd64.zip"
      sha256 "f33280ddf4d1b4fcfbce2816d917cdc66657ff585e11b5e1d53505169374525e"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/cmc-linux-arm64.zip"
      sha256 "518284ce54e0cce6c85ab29caa7763403d20ef2fea9ae5d8f207a0b69f5bd283"
    end
    on_intel do
      url "https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/cmc-linux-amd64.zip"
      sha256 "6060ca3c07b21f34cca601fcce50a2afa6760f511f9557301f61f02d98dd2c30"
    end
  end

  def install
    bin.install "bin/cmc", "bin/agent" => "cmc-agent"
    libexec.install "bin/cmc-server", "web", "THIRD_PARTY_NOTICES.txt"
    (bin/"cmc-server").write_env_script libexec/"cmc-server", CMC_WEB: libexec/"web/dist"
  end
end
