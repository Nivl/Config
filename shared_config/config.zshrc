#!/bin/env zsh

export DEV_ROOT="${DEV_ROOT:-"$HOME/dev"}"
mkdir -p "$DEV_ROOT"
export WORKTREES_ROOT="${WORKTREES_ROOT:-"$DEV_ROOT/worktrees"}"
mkdir -p "$WORKTREES_ROOT"
export REPOS_ROOT="${REPOS_ROOT:-"$DEV_ROOT/repos"}"
mkdir -p "$REPOS_ROOT"
export SDKS_ROOT="${SDKS_ROOT:-"$DEV_ROOT/sdks"}"
mkdir -p "$SDKS_ROOT"

# Shared
export PATH="$HOME/.melvin/config/shared_config/.bin-remote":$PATH

# All the stuff installed by brew, that needs their bin directories
# to be added to PATH
brew_installed=(
  'rustup' # rust
  # libpq conflicts with the package postgres.
  # libpq only has client tools (psql, pq_dump, etc) while postgres
  # has everything
  'libpq'
)
for package in $brew_installed; do
  export PATH="$HOMEBREW_PREFIX/opt/$package/bin:$PATH"
done

# Go
mkdir -p "$SDKS_ROOT/go"
export GOPATH="$SDKS_ROOT/go"
export PATH=$PATH:$GOPATH/bin

# GNU grep
if [ -d "$HOMEBREW_PREFIX/opt/grep" ]; then
  export PATH="$HOMEBREW_PREFIX/opt/grep/libexec/gnubin:$PATH"
fi

# google cloud
# https://cloud.google.com/sdk/docs/install

# The next line updates PATH for the Google Cloud SDK.
if [ -f "$SDKS_ROOT/google-cloud-sdk/path.zsh.inc" ]; then
  . "$SDKS_ROOT/google-cloud-sdk/path.zsh.inc"
fi

# The next line enables shell command completion for gcloud.
if [ -f "$SDKS_ROOT/google-cloud-sdk/completion.zsh.inc" ]; then
  . "$SDKS_ROOT/google-cloud-sdk/completion.zsh.inc"
fi

# Node
export NVM_DIR="$SDKS_ROOT/nvm"
mkdir -p "$NVM_DIR"
# --no-use skips nvm_auto on shell load (~1.4s win). Run `nvm use` manually
# when entering a Node project, or add a chpwd hook if you want .nvmrc auto-switch.
if [ -e "$HOMEBREW_PREFIX/opt/nvm/nvm.sh" ]; then
  source "$HOMEBREW_PREFIX/opt/nvm/nvm.sh" --no-use
fi

# NPM
export YARN_CACHE_FOLDER="$SDKS_ROOT/yarn/cache"
mkdir -p "$YARN_CACHE_FOLDER"
export NPM_CONFIG_CACHE="$SDKS_ROOT/npm"
mkdir -p "$NPM_CONFIG_CACHE"

export PNPM_HOME="$SDKS_ROOT/pnpm"
case ":$PATH:" in
*":$PNPM_HOME:"*) ;;
*) export PATH="$PNPM_HOME:$PATH" ;;
esac
# pnpm end

alias emacs='\emacs -nw'
alias cd..='cd ..'
alias lss='less'
alias grep='grep --color'
alias rm='rm -i'
alias reload=". $HOME/.zshrc"
alias extract-pkg="pkgutil --expand-full " # usage extract-pkg [pkg] [out_dir]

alias lsd='lsd --config-file="$HOME/.melvin/config/shared_config/lsd.yaml"'
alias ls='lsd -hF'
alias lt='lsd --tree'
alias ll='lsd -l'
alias lla='lsd -la'
alias lla='lsd -la'
alias la='lsd -a'
alias prs='gh pr list --author "@me"'
alias pr='gh pr'

export EDITOR='emacs'
export PAGER='less'
export LESS="R --quit-if-one-screen"
export CLICOLOR=1

# record terminal to file
function rec {
  local dir="$HOME/Documents/term_rec"

  if [ -z "$1" ]; then
    echo "usage: rec [-adkpqr] [-F pipe] [-t time] output-file-name"
  fi

  local flags
  local outfile=$1

  if [ "${#@[*]}" -gt "1" ]; then
    flags="${@:1:$#@-1}"
    outfile=${*:$#}
  fi

  mkdir -p "$dir"

  script $flags "$dir/$outfile"
}

function findport {
  if [ -z "$1" ]; then
    echo "usage: findport port-number"
  fi

  lsof -nP -i4TCP:$1 | grep LISTEN
}

function erase {
  if [ -z "$1" ]; then
    echo "usage: erase _directory_"
  fi

  mkdir -p trash

  # mkdir -p trash ; rsync -a --delete trash/ "$1" && rmdir trash
  for dir in "$@"; do
    rsync -aP --delete trash/ "$dir"
    rmdir "$dir"
  done

  rm -rf trash
}

function code {
  if [[ "$(command -v code)" == /* ]]; then
    command code "$@"
  else
    code-insiders "$@"
  fi
}

function is-go-repo {
  return $(test -e "go.mod")
}

# TODO(melvin): figure out a clean not-too-hacky way to clean that up
function run {
  if [ -e ".nvmrc" ]; then
    nvm install
  fi

  if [ -e "yarn.lock" ]; then
    yarn "$@"
  elif [ -e "pnpm-lock.yaml" ]; then
    pnpm "$@"
  elif [ -e "nx.json" ]; then
    nx "$@"
  elif [ -e "bun.lock" ]; then
    bun run "$@"
  elif [ -e "package-lock.json" ]; then
    npm run "$@"
  elif [ -e "Makefile" ]; then
    make "$@"
  elif is-go-repo; then
    task "$@"
  elif [ -e "manage.py" ]; then
    python manage.py "$@"
  else
    echo "Nothing to run"
    return 1
  fi
}

function add {
  if [ -e "yarn.lock" ]; then
    yarn add "$@"
  elif [ -e "pnpm-lock.yaml" ]; then
    pnpm add "$@"
  elif [ -e "bun.lock" ]; then
    bun add "$@"
  elif [ -e "package-lock.json" ]; then
    npm install "$@"
  elif is-go-repo; then
    go get "$@"
  elif [ -d ".venv" ]; then
    pip install "$@"
    pip freeze >requirements.txt
  else
    echo "Nothing to run"
    return 1
  fi
}

function install {
  if [ -e "yarn.lock" ]; then
    yarn install
  elif [ -e "pnpm-lock.yaml" ]; then
    pnpm install
  elif [ -e "bun.lock" ]; then
    bun install
  elif [ -e "package-lock.json" ]; then
    npm install
  elif [ -e "go.mod" ]; then
    go mod tidy
  elif [ -d ".venv" ]; then
    pip freeze >requirements.txt
  else
    echo "Nothing to run"
    return 1
  fi
}

function lint {
  if [ -e "Makefile" ]; then
    make lint "$@"
  elif is-go-repo; then
    golangci-lint run ./... "$@"
  else
    run lint "$@"
  fi
}

function cl() {
  if [ -z "$1" ]; then
    echo "cl <repo-name | user/repo-name | git@host:user/repo-name.git | https://host/user/repo-name.git>"
    return 1
  fi

  local default_host="${GIT_HOST:-git@github.com}"
  local default_user="${GIT_CLONE_USER_NAME:-Nivl}"

  local host user repo_name local_path clone_url

  if [[ "$1" =~ '^git@([^:]+):([^/]+)/(.+)\.git$' ]]; then
    # Case: git@github.com:Nivl/Config.git
    host="git@${match[1]}"
    user="${match[2]}"
    repo_name="${match[3]}"
    clone_url="$1"
    local_path="${match[1]}/${user}/${repo_name}"
  elif [[ "$1" =~ '^https://([^/]+)/([^/]+)/([^/]+)$' ]]; then
    # Case: https://gitlab.com/user/repo.git
    host="git@${match[1]}"
    user="${match[2]}"
    repo_name="${match[3]%.git}"
    clone_url="$1"
    local_path="${match[1]}/${user}/${repo_name}"
  elif [[ "$1" =~ '/' ]]; then
    # Case: user/repo
    user="${1%%/*}"
    repo_name="${1#*/}"
    host="$default_host"
    local_path="${default_host#git@}/${user}/${repo_name}"
    clone_url="${host}:${user}/${repo_name}.git"
  else
    # Case: repo-name only
    user="$default_user"
    repo_name="$1"
    host="$default_host"
    local_path="${default_host#git@}/${user}/${repo_name}"
    clone_url="${host}:${user}/${repo_name}.git"
  fi

  local dest="$REPOS_ROOT/${local_path}"

  if [ -d "$dest" ]; then
    echo "Repository already exists at ${dest}, skipping clone."
  else
    mkdir -p "$dest"
    git clone "$clone_url" "$dest"
  fi

  cd "$dest"
}

function keygen() {
  local size="${1:-32}"

  print $(cat /dev/urandom | LC_ALL=C tr -dc 'a-zA-Z0-9' | fold -w "$size" | head -n 1)
}

# No leading underscore on the wt helpers. Claude Code's shell snapshot drops _-prefixed functions, so wt would fail in agent shells.
function wt_should_copy_ignored_path() {
  local path="${1%/}"

  case "$path" in
  .git | .git/* | */.git | */.git/*)
    return 1
    ;;
  .cache | .cache/* | */.cache | */.cache/*)
    return 1
    ;;
  .next | .next/* | */.next | */.next/*)
    return 1
    ;;
  .turbo | .turbo/* | */.turbo | */.turbo/*)
    return 1
    ;;
  .pnpm-store | .pnpm-store/* | */.pnpm-store | */.pnpm-store/*)
    return 1
    ;;
  .yarn/cache | .yarn/cache/* | */.yarn/cache | */.yarn/cache/*)
    return 1
    ;;
  coverage | coverage/* | */coverage | */coverage/*)
    return 1
    ;;
  dist | dist/* | */dist | */dist/*)
    return 1
    ;;
  build | build/* | */build | */build/*)
    return 1
    ;;
  out | out/* | */out | */out/*)
    return 1
    ;;
  tmp | tmp/* | */tmp | */tmp/* | */temp | */temp/*)
    return 1
    ;;
  *.log | *-logs)
    return 1
    ;;
  esac

  return 0
}

function wt() {
  if [ -z "$1" ]; then
    echo "wt <feature-name>"
    return 1
  fi

  local feature_name="$1"
  local project_dir
  project_dir=$(git rev-parse --show-toplevel) || return 1

  # We put the worktree in a folder named after the repo's origin URL,
  # to avoid conflicts between repos with the same name.
  local wk_root="$WORKTREES_ROOT"
  local remote_url
  remote_url=$(git -C "$project_dir" config --get remote.origin.url) || return 1
  local wk_project_path="$remote_url"
  local path_separator="/"

  case "$wk_project_path" in
  https://* | http://*)
    wk_project_path="${wk_project_path#https://}"
    wk_project_path="${wk_project_path#http://}"
    ;;
  git@*:*)
    wk_project_path="${wk_project_path#git@}"
    wk_project_path="${wk_project_path/:/$path_separator}"
    ;;
  esac

  wk_project_path="${wk_project_path%.git}"

  local worktree_parent="$wk_root/$wk_project_path"
  mkdir -p "$worktree_parent"

  # Define the full path of the new worktree folder
  local worktree_path="${worktree_parent}/${feature_name}"
  local existing_worktree_path
  existing_worktree_path="$(
    git -C "$project_dir" worktree list --porcelain | awk -v branch="refs/heads/$feature_name" '
      $1 == "worktree" {
        path = substr($0, 10)
        next
      }

      $1 == "branch" {
        if (substr($0, 8) == branch) {
          print path
          exit
        }
      }
    '
  )" || return 1

  if [ -n "$existing_worktree_path" ]; then
    worktree_path="$existing_worktree_path"
    echo "Using existing worktree '$worktree_path'."
  else
    # Refuse to clobber a stale directory at worktree_path. Without this
    # guard, `git worktree add` would fail with an opaque "already
    # exists" error and we'd still cd into the bogus path below.
    if [ -e "$worktree_path" ]; then
      echo "wt: '$worktree_path' already exists but is not a registered worktree. Remove it or pick a different feature name." >&2
      return 1
    fi
    # Reuse an existing local branch when available; otherwise create it.
    if git -C "$project_dir" show-ref --verify --quiet "refs/heads/$feature_name"; then
      git -C "$project_dir" worktree add "$worktree_path" "$feature_name" || return 1
    else
      git -C "$project_dir" worktree add -b "$feature_name" "$worktree_path" || return 1
    fi
  fi

  if [ -z "$existing_worktree_path" ]; then
    local ignored_path
    while IFS= read -r ignored_path; do
      local relative_path="${ignored_path%/}"

      [ -n "$relative_path" ] || continue

      if ! wt_should_copy_ignored_path "$relative_path"; then
        continue
      fi

      echo "Copying '$relative_path' to worktree..."
      (
        cd "$project_dir" || exit 1
        rsync -aR -- "$relative_path" "$worktree_path"
      ) || return 1
    done < <(
      git -C "$project_dir" ls-files --others --ignored --exclude-standard --directory --no-empty-directory
    )
  fi

  cd "$worktree_path" || return 1

  echo "Ready to work."
}

function wt_confirm_done_delete() {
  local answer

  while true; do
    echo "Worktree has uncommitted or unpushed changes."
    read "answer?Type 'continue' to force delete or 'cancel' to abort: "

    case "$answer" in
    continue)
      return 0
      ;;
    cancel | "")
      echo "Canceled wt-done."
      return 1
      ;;
    *)
      echo "Please type 'continue' or 'cancel'."
      ;;
    esac
  done
}

function wt_cleanup_worktree_dirs() {
  local worktree_path="$1"
  local branch_name="$2"
  local current_path="$worktree_path"
  local remaining_branch="$branch_name"

  while true; do
    if [ -e "$current_path" ]; then
      rmdir "$current_path" 2>/dev/null || break
    fi

    case "$remaining_branch" in
    */*)
      remaining_branch="${remaining_branch%/*}"
      current_path="${current_path%/*}"
      ;;
    *)
      break
      ;;
    esac
  done
}

function wt_done() {
  local project_dir
  project_dir=$(git rev-parse --show-toplevel 2>/dev/null) || {
    echo "wt-done must be run inside a Git repository."
    return 1
  }
  local git_dir common_dir
  git_dir=$(git rev-parse --git-dir) || return 1
  common_dir=$(git rev-parse --git-common-dir) || return 1

  if [ "$git_dir" = "$common_dir" ]; then
    echo "wt-done only works inside a linked worktree."
    return 1
  fi

  local branch_name
  branch_name=$(git symbolic-ref --quiet --short HEAD) || {
    echo "wt-done could not determine the current branch."
    return 1
  }
  local has_uncommitted=false
  local has_unpushed=false

  if [ -n "$(git status --porcelain --untracked-files=normal)" ]; then
    has_uncommitted=true
  fi

  if git rev-parse --verify --quiet '@{upstream}' >/dev/null; then
    if [ "$(git rev-list --count '@{upstream}..HEAD')" -gt 0 ]; then
      has_unpushed=true
    fi
  else
    has_unpushed=true
  fi

  local redirect_target="${common_dir%.git}"
  if [ ! -d "$redirect_target" ]; then
    redirect_target="$REPOS_ROOT"
  fi

  local -a remove_args
  if $has_uncommitted || $has_unpushed; then
    wt_confirm_done_delete || return 1
    remove_args=(--force)
  else
    remove_args=()
  fi

  cd "$redirect_target" || return 1
  git --git-dir="$common_dir" worktree remove "${remove_args[@]}" "$project_dir" || return 1
  git --git-dir="$common_dir" branch -D "$branch_name" || return 1
  wt_cleanup_worktree_dirs "$project_dir" "$branch_name"

  echo "Deleted worktree '$project_dir' and branch '$branch_name'."
}

alias wt-done='wt_done'

function wt_exit() {
  local project_dir
  project_dir=$(git rev-parse --show-toplevel 2>/dev/null) || {
    echo "wt-exit must be run inside a Git repository."
    return 1
  }
  local git_dir common_dir
  git_dir=$(git rev-parse --git-dir) || return 1
  common_dir=$(git rev-parse --git-common-dir) || return 1

  if [ "$git_dir" = "$common_dir" ]; then
    echo "wt-exit only works inside a linked worktree."
    return 1
  fi

  local redirect_target="${common_dir%.git}"
  if [ ! -d "$redirect_target" ]; then
    echo "Repo's root directory not found."
    return 1
  fi

  cd "$redirect_target" || return 1

  echo "Back to '$redirect_target'."
}

alias wt-exit='wt_exit'
