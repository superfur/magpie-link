class MagpieLink < Formula
  desc "SSH tunnel to a remote LLM gateway with a local panel and tray icon"
  homepage "https://github.com/superfur/magpie-link"
  url "https://github.com/superfur/magpie-link/archive/refs/tags/v1.1.0.tar.gz"
  sha256 "1086ba51c5f86143dd6e228fb3ab733bd1d2f057da85dad542972de016fed562"
  license "MIT"
  head "https://github.com/superfur/magpie-link.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w")
    # The same short commands the install scripts provide on every system.
    (bin/"ml").write "#!/bin/sh\nexec \"#{opt_bin}/magpie-link\" claude \"$@\"\n"
    (bin/"ml-reconnect").write "#!/bin/sh\nexec \"#{opt_bin}/magpie-link\" reconnect\n"
    chmod 0755, [bin/"ml", bin/"ml-reconnect"]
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
