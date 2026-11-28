class MagpieLink < Formula
  desc "SSH tunnel to a remote LLM gateway with a local panel and tray icon"
  homepage "https://github.com/superfur/magpie-link"
  url "https://github.com/superfur/magpie-link/archive/refs/tags/v1.0.0.tar.gz"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"
  license "MIT"
  head "https://github.com/superfur/magpie-link.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w")
  end

  service do
    run [opt_bin/"magpie-link", "run"]
    keep_alive crashed: true
    log_path var/"log/magpie-link.log"
    error_log_path var/"log/magpie-link.log"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/magpie-link version")
  end
end
