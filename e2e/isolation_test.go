package e2e

import "testing"

// polluteSystem (as root) and polluteHome (as the exec user) give the
// target its own nvim/git setup, none of which may leak into rnvim's nvim
// or be hidden from tools nvim launches.
const polluteSystem = `set -e
mkdir -p /etc/xdg/nvim /usr/share/nvim/site/plugin
echo 'let g:sysinit = 1' > /etc/xdg/nvim/sysinit.vim
echo 'let g:site = 1' > /usr/share/nvim/site/plugin/rnvim_e2e.vim
`

const polluteHome = `set -e
mkdir -p "$HOME/.config/nvim" "$HOME/.config/git"
echo 'let g:theirs = 1' > "$HOME/.config/nvim/init.vim"
git config --file "$HOME/.config/git/config" user.name TargetUser
`

func checkIsolation(t *testing.T, p probe) {
	t.Helper()
	if !p.Mine {
		t.Error("local config was not loaded")
	}
	if p.Theirs || p.Sysinit || p.Site || p.Viminit {
		t.Errorf("target's own nvim setup leaked in: theirs=%v sysinit=%v site=%v viminit=%v", p.Theirs, p.Sysinit, p.Site, p.Viminit)
	}
	if p.GitUser != "TargetUser" {
		t.Errorf("git inside nvim sees user.name %q, want TargetUser (XDG config must stay reachable)", p.GitUser)
	}
	if p.ChildXDG != "" {
		t.Errorf("XDG_CONFIG_HOME=%q leaked to nvim's child processes", p.ChildXDG)
	}
}
