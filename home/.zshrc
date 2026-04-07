# ══════════════════════════════════════════════════════════════════
# 1. Core environment
# ══════════════════════════════════════════════════════════════════
FPATH="/usr/local/share/zsh/site-functions:${FPATH}"
if locale -a 2>/dev/null | grep -Eiq '^(en_US\.utf-?8|en_US\.UTF-8)$'; then
  export LANG=en_US.UTF-8 LANGUAGE=en_US.UTF-8 LC_ALL=en_US.UTF-8
elif locale -a 2>/dev/null | grep -Eiq '^(C\.utf-?8|C\.UTF-8)$'; then
  export LANG=C.UTF-8 LANGUAGE=C.UTF-8
  unset LC_ALL
else
  export LANG="${LANG:-C}" LANGUAGE="${LANGUAGE:-${LANG:-C}}"
  unset LC_ALL
fi
export TERM=xterm-256color EDITOR=vim
export REPOS="${HOME}/repos"
export GOROOT="/usr/local/go"
export GOPATH="${HOME}/repos/go"
export PATH="${HOME}/.local/bin:$PATH"
export PATH="${GOROOT}/bin:${GOPATH}/bin:$PATH"
export PATH="${KREW_ROOT:-${HOME}/.krew}/bin:$PATH"

# Laidback core workspace/system variables (minimal required set)
export LAIDBACK_WORKSPACE="${LAIDBACK_WORKSPACE:-$HOME/workspace}"
export LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-$LAIDBACK_WORKSPACE/github.com/laidback/laidback-system}"

# Ensure MISE_ENV is set (empty = dev profile) so starship and scripts
# can reference it without tripping nounset.  See: mise-cookbook/shell-tricks
export MISE_ENV="${MISE_ENV:-}"

# Make mise-managed tools available before oh-my-zsh plugins load.
for _mise_bin in "$HOME/.local/bin/mise" /opt/homebrew/bin/mise /usr/local/bin/mise; do
  if [[ -x "$_mise_bin" ]]; then
    _mise_init="$($_mise_bin activate zsh 2>/dev/null)" || _mise_init=""
    [[ -n "$_mise_init" ]] && eval "$_mise_init"
    break
  fi
done
unset _mise_bin _mise_init

# ══════════════════════════════════════════════════════════════════
# 2. Oh-My-Zsh
# ══════════════════════════════════════════════════════════════════
export ZSH="${HOME}/.oh-my-zsh"
export ZSH_CUSTOM="${HOME}/.oh-my-zsh/custom"
ZSH_THEME="lc-magic"
HISTCONTROL=ignoreboth
unsetopt share_history

plugins=(
  golang
  kubectl
  history-substring-search
  zsh-autosuggestions
  zsh-syntax-highlighting
  zsh-vi-mode
  zoxide
)
if [[ -f "${ZSH}/oh-my-zsh.sh" ]]; then
  source "${ZSH}/oh-my-zsh.sh"
else
  echo "warning: Oh My Zsh not found at ${ZSH}/oh-my-zsh.sh" >&2
fi

# ── Vi-mode (after oh-my-zsh) ─────────────────────────────────────
bindkey -v
ZVM_LINE_INIT_MODE=$ZVM_MODE_INSERT
ZVM_VI_INSERT_ESCAPE_BINDKEY=jk
ZVM_VI_VISUAL_ESCAPE_BINDKEY=jk
(( $+functions[autosuggest-accept] )) && bindkey '^ ' autosuggest-accept
ZSH_AUTOSUGGEST_STRATEGY=(history completion)

# ══════════════════════════════════════════════════════════════════
# 4. Cloud-native: Kubernetes · AWS · IaC
# ══════════════════════════════════════════════════════════════════
export KUBECONFIG="${HOME}/.kube/kind"

# Completions
autoload bashcompinit && bashcompinit
autoload -Uz compinit && compinit -u
autoload -U zrecompile && zrecompile -p ~/.{zcompdump,zshrc} > /dev/null 2>&1
command -v helm &>/dev/null && . <(helm completion zsh)
command -v flux &>/dev/null && . <(flux completion zsh)
command -v glab &>/dev/null && . <(glab completion -s zsh)
command -v aws_completer &>/dev/null && complete -C "$(command -v aws_completer)" aws
command -v mirrord &>/dev/null && . <(mirrord completions zsh)
command -v k8sgpt  &>/dev/null && . <(k8sgpt completion zsh)

# ══════════════════════════════════════════════════════════════════
# 5. Context switching (ktx-pattern: pick → export)
# ══════════════════════════════════════════════════════════════════
ktx() {
  local -a kubeconfigs
  local selected

  (( $+commands[gum] )) || { echo "gum is required for ktx" >&2; return 1; }
  [[ -d "$HOME/.kube" ]] || { echo "No kubeconfig directory: $HOME/.kube" >&2; return 1; }

  while IFS= read -r kubeconfig; do
    [[ -n "$kubeconfig" ]] && kubeconfigs+=("$kubeconfig")
  done < <(find -L "$HOME/.kube" -maxdepth 1 -type f 2>/dev/null | sort)

  [[ ${#kubeconfigs[@]} -gt 0 ]] || { echo "No kubeconfig files found in $HOME/.kube" >&2; return 1; }

  selected="$(printf '%s\n' "${kubeconfigs[@]}" | gum choose --header 'Kubeconfig:')"
  [[ -n "$selected" ]] || return 1
  export KUBECONFIG="$selected"
  echo "KUBECONFIG -> $KUBECONFIG"
}

# Kubernetes — namespace picker
kns() {
  local -a namespaces
  local selected

  (( $+commands[gum] )) || { echo "gum is required for kns" >&2; return 1; }
  (( $+commands[kubectl] )) || { echo "kubectl is required for kns" >&2; return 1; }

  while IFS= read -r namespace; do
    [[ -n "$namespace" ]] && namespaces+=("$namespace")
  done < <(kubectl get namespaces -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null | sort)

  [[ ${#namespaces[@]} -gt 0 ]] || { echo "No namespaces available in current cluster context" >&2; return 1; }

  selected="$(printf '%s\n' "${namespaces[@]}" | gum filter --header 'Namespace:')"
  [[ -n "$selected" ]] || return 1
  kubectl config set-context --current=true --namespace="$selected"
  echo "namespace -> $selected"
}

# AWS — profile picker
atx() {
  local -a profiles
  local selected

  (( $+commands[gum] )) || { echo "gum is required for atx" >&2; return 1; }
  [[ -f "$HOME/.aws/config" ]] || { echo "AWS config not found: $HOME/.aws/config" >&2; return 1; }

  while IFS= read -r profile; do
    [[ -n "$profile" ]] && profiles+=("$profile")
  done < <(grep '^\[profile ' "$HOME/.aws/config" 2>/dev/null | sed 's/^\[profile //; s/\]$//' | sort -u)

  [[ ${#profiles[@]} -gt 0 ]] || { echo "No AWS profiles found in $HOME/.aws/config" >&2; return 1; }

  selected="$(printf '%s\n' "${profiles[@]}" | gum choose --header 'AWS profile:')"
  [[ -n "$selected" ]] || return 1
  export AWS_PROFILE="$selected"
  echo "AWS_PROFILE -> $AWS_PROFILE"
}

# OpenClaw — decrypt sops profile → active.env → restart gateway
ocx() {
  local -a profiles
  local secrets_dir="$HOME/.laidback/secrets" active="$HOME/.openclaw/active.env" p

  (( $+commands[gum] )) || { echo "gum is required for ocx" >&2; return 1; }

  while IFS= read -r profile_path; do
    [[ -n "$profile_path" ]] && profiles+=("$(basename "$profile_path" .sops.env)")
  done < <(find "$secrets_dir" -maxdepth 1 -type f -name '*.sops.env' 2>/dev/null | sort)

  [[ ${#profiles[@]} -gt 0 ]] || { echo "No OpenClaw profiles found in $secrets_dir" >&2; return 1; }

  p="$(printf '%s\n' "${profiles[@]}" | gum choose --header 'OpenClaw account:')"
  [[ -z "$p" ]] && return
  sops decrypt "$secrets_dir/$p.sops.env" > "$active" && chmod 600 "$active"
  systemctl --user restart openclaw-gateway && echo "OpenClaw -> $p"
}

wtx() {
  local -a workspaces
  local selected

  (( $+commands[gum] )) || { echo "gum is required for wtx" >&2; return 1; }

  while IFS= read -r workspace_config; do
    [[ -n "$workspace_config" ]] && workspaces+=("$(dirname "$workspace_config")")
  done < <(find "$HOME" -maxdepth 3 -name 'laidback-workspace.json' 2>/dev/null | sort)

  [[ ${#workspaces[@]} -gt 0 ]] || { echo "No workspace configs found under $HOME" >&2; return 1; }

  selected="$(printf '%s\n' "${workspaces[@]}" | sort -u | gum choose --header 'Workspace:')"
  [[ -n "$selected" ]] || return 1
  export LAIDBACK_WORKSPACE="$selected"
  export LAIDBACK_SYSTEM="$LAIDBACK_WORKSPACE/github.com/laidback/laidback-system"
  echo "workspace -> $LAIDBACK_WORKSPACE"
  echo "system -> $LAIDBACK_SYSTEM"
}

# ══════════════════════════════════════════════════════════════════
# 6. Aliases
# ══════════════════════════════════════════════════════════════════
# Kubernetes
alias kgflux='kubectl get gitrepositories,helmrepositories,helmcharts,helmreleases,kustomizations,ingres,alerts --all-namespaces'
# Git
alias glog='git log --graph --pretty="%C(yellow) Hash: %h %C(blue)Date: %ad %C(red) Message: %s " --date=human'
alias gco='git checkout -B $(gum input --prompt "branch name: ")'
alias gap='git add . && git commit -m"$(gum input --prompt "commit message: ")" && git push'
# Shell
alias pwd="pwd -P"

# ══════════════════════════════════════════════════════════════════
# 7. Prompt + local overrides (last)
# ══════════════════════════════════════════════════════════════════
command -v starship &>/dev/null && eval "$(starship init zsh)"
[ -f ~/.config/laidback/motd.sh ] && source ~/.config/laidback/motd.sh
[ -f ~/.zshrc.local ] && source ~/.zshrc.local

# vim: ts=4 sw=4 expandtab
