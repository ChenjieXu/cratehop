class Cratehop < Formula
  desc "Transfer Docker images over SSH and plan batches offline"
  homepage "https://github.com/ChenjieXu/cratehop"
  version "0.4.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-darwin-arm64.zip"
      sha256 "82a688107009b4eaa549a968c1878c3c43c88fdc10880b54dfc117869a83c487"
    end

    on_intel do
      url "https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-darwin-amd64.zip"
      sha256 "02d318fd6319665fd85edb080b151468826935485e3ca099957b402cc55ed2c2"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-linux-arm64.zip"
      sha256 "854793fbac427f3ebd8ab90e537b73c3afa9679b293533e6e0f794bcc36a9996"
    end

    on_intel do
      url "https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-linux-amd64.zip"
      sha256 "779092aa8dc82a1c1c307b1d3dd0aad46389829540663c800d4a6b2cf25bdad8"
    end
  end

  def install
    bin.install "cratehop"
    doc.install "ThirdPartyNotices.txt"
  end

  test do
    assert_equal version.to_s, shell_output("#{bin}/cratehop version").strip
    (testpath/"images.txt").write "nginx:1.27-alpine\nredis:7.4\nalpine\nalpine:latest\n"
    plan = JSON.parse(shell_output("#{bin}/cratehop plan --file images.txt --json"))
    assert_equal ["nginx:1.27-alpine", "redis:7.4", "alpine:latest"], plan.fetch("images")
    assert_equal 1, plan.fetch("duplicates")
    assert_empty plan.fetch("issues")
  end
end
