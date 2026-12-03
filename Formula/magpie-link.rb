class MagpieLink < Formula
  desc "SSH tunnel to a remote LLM gateway with a local panel and tray icon"
  homepage "https://github.com/superfur/magpie-link"
  url "https://github.com/superfur/magpie-link/archive/refs/tags/v1.1.2.tar.gz"
  sha256 "b9d1f292371d11254d1029c66ba0e26f192c6c793251b6c9e784543ad4865b65"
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
