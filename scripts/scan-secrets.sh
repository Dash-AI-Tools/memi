#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

usage() {
  cat >&2 <<'EOF'
Usage:
  scan-secrets.sh --all
  scan-secrets.sh --range <base> <tip>
  scan-secrets.sh
EOF
}

is_zero_sha() {
  local s="${1:-}"
  [[ -z "$s" ]] && return 0
  [[ "$s" =~ ^0+$ ]]
}

is_dotenv_path() {
  local base
  base=$(basename "$1")
  [[ "$base" == ".env.example" ]] && return 1
  [[ "$base" == ".env" ]] && return 0
  case "$base" in
    .env.*) return 0 ;;
  esac
  return 1
}

is_binary_path() {
  local ext="${1##*.}"
  case "$ext" in
    png|jpg|jpeg|gif|webp|ico|pdf|woff|woff2|ttf|otf|eot|zip|gz|tgz|bin)
      return 0
      ;;
  esac
  return 1
}

looks_real() {
  local val="$1"
  [[ -n "$val" ]] || return 1
  case "$val" in
    change-me*) return 1 ;;
  esac
  case "$val" in
    '<'*) [[ "$val" == *'>' ]] && return 1 ;;
  esac
  case "$val" in
    '$'*) return 1 ;;
  esac
  case "$val" in
    *...*|*…*) return 1 ;;
  esac

  if [[ "$val" =~ ^[0-9a-fA-F]{16,}$ ]]; then
    return 0
  fi
  if [[ "$val" =~ ^memi_[a-zA-Z0-9]{16,}$ ]]; then
    return 0
  fi
  if [[ ${#val} -ge 32 ]] && [[ "$val" =~ ^[A-Za-z0-9+/_=-]+$ ]]; then
    local has_digit=0 has_lower=0 has_upper=0
    local i c
    for ((i = 0; i < ${#val}; i++)); do
      c=${val:i:1}
      case "$c" in
        [0-9]) has_digit=1 ;;
        [a-z]) has_lower=1 ;;
        [A-Z]) has_upper=1 ;;
      esac
    done
    if [[ $has_digit -eq 1 ]] || [[ $has_lower -eq 1 && $has_upper -eq 1 ]]; then
      return 0
    fi
  fi
  return 1
}

sensitive_name() {
  local name="$1"
  case "$name" in
    *PASSWORD*|*SECRET*|*ACCESS_KEY*|*API_KEY*|*TOKEN*) return 0 ;;
  esac
  return 1
}

strip_export() {
  local line="$1"
  if [[ "$line" =~ ^[[:space:]]*export[[:space:]]+(.+)$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
  else
    printf '%s' "$line"
  fi
}

parse_assignment() {
  local line="$1"
  line=$(strip_export "$line")
  line="${line#"${line%%[![:space:]]*}"}"
  if [[ "$line" =~ ^([A-Za-z_][A-Za-z0-9_]*)[[:space:]]*=[[:space:]]*(.*)$ ]]; then
    ASSIGN_NAME="${BASH_REMATCH[1]}"
    ASSIGN_VAL="${BASH_REMATCH[2]}"
    ASSIGN_SEP='='
    return 0
  fi
  if [[ "$line" =~ ^([A-Za-z_][A-Za-z0-9_]*)[[:space:]]*:[[:space:]]*(.*)$ ]]; then
    ASSIGN_NAME="${BASH_REMATCH[1]}"
    ASSIGN_VAL="${BASH_REMATCH[2]}"
    ASSIGN_SEP=':'
    return 0
  fi
  return 1
}

unquote_value() {
  local val="$1"
  val="${val%%#*}"
  val="${val%"${val##*[![:space:]]}"}"
  if [[ "$val" =~ ^\"(.*)\"$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
    return
  fi
  if [[ "$val" =~ ^\'(.*)\'$ ]]; then
    printf '%s' "${BASH_REMATCH[1]}"
    return
  fi
  printf '%s' "$val"
}

report() {
  FINDINGS=$((FINDINGS + 1))
  printf '%s\n' "$1" >&2
}

scan_content() {
  local commit="$1"
  local path="$2"
  local content="$3"
  local line_num=0 line

  if is_binary_path "$path"; then
    return 0
  fi

  while IFS= read -r line || [[ -n "$line" ]]; do
    line_num=$((line_num + 1))

    if [[ "$line" =~ -----BEGIN\ ([A-Z]+\ )?PRIVATE\ KEY----- ]]; then
      report "$commit $path:$line_num private-key"
    fi

    if [[ "$line" =~ AKIA[0-9A-Z]{16} ]]; then
      report "$commit $path:$line_num aws-access-key"
    fi

    # Long lines (minified CSS, JSON) make bash assignment parsing too slow.
    if [[ ${#line} -gt 400 ]]; then
      continue
    fi

    if parse_assignment "$line"; then
      local name="$ASSIGN_NAME"
      local val
      val=$(unquote_value "$ASSIGN_VAL")

      if sensitive_name "$name"; then
        if looks_real "$val"; then
          report "$commit $path:$line_num secret-assignment"
        fi
      fi

      if [[ "$name" == *DATABASE_URL* ]]; then
        if looks_real_url_password "$val"; then
          report "$commit $path:$line_num database-url"
        fi
      fi
    fi

    if [[ "$line" =~ [A-Za-z][A-Za-z0-9+.-]*://[^:@[:space:]]+:([^@[:space:]]+)@ ]]; then
      local pass="${BASH_REMATCH[1]}"
      if [[ -n "$pass" ]] && looks_real "$pass"; then
        report "$commit $path:$line_num database-url"
      fi
    fi
  done < <(printf '%s\n' "$content")
}

looks_real_url_password() {
  local val="$1"
  val=$(unquote_value "$val")
  local pass
  pass=$(printf '%s' "$val" | sed -nE 's|^[A-Za-z][A-Za-z0-9+.-]*://[^:@/]+:([^@]+)@.*|\1|p')
  [[ -n "$pass" ]] && looks_real "$pass"
}

scan_blob() {
  local commit="$1"
  local path="$2"
  local blob="$3"

  if is_dotenv_path "$path"; then
    report "$commit $path:0 dotenv-file"
  fi

  if is_binary_path "$path"; then
    return 0
  fi

  local content
  if ! content=$(git cat-file -p "$blob" 2>/dev/null); then
    echo "scan-secrets: cannot read blob $blob" >&2
    exit 2
  fi

  scan_content "$commit" "$path" "$content"
}

commit_for_blob() {
  local base="$1"
  local tip="$2"
  local blob="$3"
  local found
  if is_zero_sha "$base"; then
    found=$(git rev-list -1 "$tip" --find-object="$blob" 2>/dev/null || true)
  else
    found=$(git rev-list -1 "$base..$tip" --find-object="$blob" 2>/dev/null || true)
  fi
  if [[ -n "$found" ]]; then
    printf '%s' "$found"
  else
    printf '%s' "$tip"
  fi
}

scan_rev_list_objects() {
  local base="$1"
  local tip="$2"
  local rev_args
  if is_zero_sha "$base"; then
    rev_args=("$tip")
  else
    rev_args=("${base}..${tip}")
  fi

  local sha path obj_type commit
  while read -r sha path_rest; do
    path="${path_rest:-}"
    if [[ -z "$path" ]]; then
      continue
    fi
  obj_type=$(git cat-file -t "$sha" 2>/dev/null || true)
  if [[ "$obj_type" != blob ]]; then
    continue
  fi
    commit=$(commit_for_blob "$base" "$tip" "$sha")
    scan_blob "$commit" "$path" "$sha"
  done < <(git rev-list --objects "${rev_args[@]}" 2>/dev/null || { echo "scan-secrets: git rev-list failed" >&2; exit 2; })
}

scan_annotated_tag_message() {
  local tag_sha="$1"
  local content in_message message

  if ! content=$(git cat-file -p "$tag_sha" 2>/dev/null); then
    return
  fi

  in_message=0
  message=""
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ $in_message -eq 0 ]]; then
      if [[ -z "${line//[[:space:]]/}" ]]; then
        in_message=1
      fi
      continue
    fi
    if [[ -z "$message" ]]; then
      message="$line"
    else
      message="$message
$line"
    fi
  done <<EOF
$content
EOF

  if [[ -n "$message" ]]; then
    scan_content "$tag_sha" "tag-message" "$message"
  fi
}

scan_all_head() {
  local commit path mode type sha
  commit=$(git rev-parse HEAD 2>/dev/null || { echo "scan-secrets: not a git repository" >&2; exit 2; })
  while read -r mode type sha path; do
    [[ "$type" == blob ]] || continue
    scan_blob "$commit" "$path" "$sha"
  done < <(git ls-tree -r HEAD 2>/dev/null || { echo "scan-secrets: git ls-tree failed" >&2; exit 2; })
}

resolve_peeled() {
  local sha="$1"
  local t
  t=$(git cat-file -t "$sha" 2>/dev/null || echo missing)
  if [[ "$t" == tag ]]; then
    git rev-parse "${sha}^{commit}" 2>/dev/null || printf '%s' "$sha"
  else
    printf '%s' "$sha"
  fi
}

scan_push_new_ref() {
  local local_sha="$1"
  local peeled tag_type

  tag_type=$(git cat-file -t "$local_sha" 2>/dev/null || true)
  if [[ "$tag_type" == tag ]]; then
    scan_annotated_tag_message "$local_sha"
  fi
  peeled=$(resolve_peeled "$local_sha")

  local sha path obj_type commit
  while read -r sha path_rest; do
    path="${path_rest:-}"
    if [[ -z "$path" ]]; then
      continue
    fi
    obj_type=$(git cat-file -t "$sha" 2>/dev/null || true)
    if [[ "$obj_type" != blob ]]; then
      continue
    fi
    commit=$(git rev-list -1 "$peeled" --find-object="$sha" 2>/dev/null || printf '%s' "$peeled")
    scan_blob "$commit" "$path" "$sha"
  done < <(
    git rev-list --objects "$local_sha" --not --remotes 2>/dev/null \
      || git rev-list --objects "$local_sha" 2>/dev/null
  )
}

scan_hook_stdin() {
  if [[ -t 0 ]]; then
    usage
    exit 2
  fi

  local line local_ref local_sha remote_ref remote_sha
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ -z "${line//[[:space:]]/}" ]] && continue
    read -r local_ref local_sha remote_ref remote_sha <<<"$line"
    if is_zero_sha "$local_sha"; then
      continue
    fi
    if is_zero_sha "$remote_sha"; then
      scan_push_new_ref "$local_sha"
    else
      scan_rev_list_objects "$remote_sha" "$local_sha"
    fi
  done
}

FINDINGS=0

main() {
  case "${1:-}" in
    --all)
      scan_all_head
      ;;
    --range)
      [[ $# -eq 3 ]] || { usage; exit 2; }
      scan_rev_list_objects "$2" "$3"
      ;;
    '')
      scan_hook_stdin
      ;;
    *)
      usage
      exit 2
      ;;
  esac

  if [[ "$FINDINGS" -gt 0 ]]; then
    exit 1
  fi
  exit 0
}

main "$@"