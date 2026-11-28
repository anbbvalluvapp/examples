#!/bin/sh

show_help() {
    echo "Usage: $0 [tenant_src_dir|all]"
    echo ""
    echo "Examples:"
    echo "  $0 ayush       # Builds ./ayush into ../runtime/tenants/ayush/ayush.<os>.<arch>"
    echo "  $0 ./ayush     # Builds ./ayush into ../runtime/tenants/ayush/ayush.<os>.<arch>"
    echo "  $0 all         # Builds all tenant hook directories with <mnemonic>.go (default)"
    echo ""
    echo "Environment:"
    echo "  DEPLOY_DIR     Override output tenant root (default: ../runtime/tenants)"
    exit 1
}

if [ "$1" = "help" ] || [ "$1" = "--help" ] || [ "$1" = "-h" ]; then
    show_help
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PARENT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

if [ ! -d "${PARENT_DIR}/shared/shared" ] || [ ! -d "${PARENT_DIR}/shared/dmodels" ]; then
    echo "Error: Sibling repository '${PARENT_DIR}/shared' not found."
    echo "Clone https://github.com/anbbvalluvapp/shared into '${PARENT_DIR}/shared' (or run '../valluvapp/setup.sh')."
    exit 1
fi

BUILD_TARGETS="${BUILD_TARGETS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64}"
DEPLOY_DIR="${DEPLOY_DIR:-${PARENT_DIR}/runtime/tenants}"

TARGET_ROOT="${DEPLOY_DIR}"
mkdir -p "${TARGET_ROOT}"

build_tenant() {
    src_dir="$1"
    src_clean=$(echo "$src_dir" | sed 's#^./##; s#/$##')
    mnemonic=$(basename "$src_clean" | tr '[:upper:]' '[:lower:]')

    if [ -f "${SCRIPT_DIR}/${mnemonic}/${mnemonic}.go" ]; then
        src_clean="${mnemonic}"
    fi

    target_hook="${SCRIPT_DIR}/${src_clean}/${mnemonic}.go"
    if [ ! -f "${target_hook}" ]; then
        echo "Error: '${src_clean}/${mnemonic}.go' not found."
        return 1
    fi

    if ! grep -Eq '^package[[:space:]]+main' "${target_hook}"; then
        echo "Error: '${src_clean}/${mnemonic}.go' must be an executable with 'package main'."
        return 1
    fi

    out_dir="${TARGET_ROOT}/${mnemonic}"
    mkdir -p "${out_dir}"

    for pair in ${BUILD_TARGETS}; do
        os="${pair%/*}"
        arch="${pair#*/}"
        out_bin="${out_dir}/${mnemonic}.${os}.${arch}"

        echo "Building tenant hook [${mnemonic}] (${os}/${arch}) from [${src_clean}] -> ${out_bin}..."
        (
            cd "${SCRIPT_DIR}/${src_clean}" || exit 1
            GOWORK=off CGO_ENABLED=0 GOOS="${os}" GOARCH="${arch}" go build -ldflags "-s -w" -o "${out_bin}.tmp" .
        )
        if [ $? -ne 0 ]; then
            rm -f "${out_bin}.tmp"
            echo "Error: Failed to build ${os}/${arch} tenant hook [${mnemonic}]."
            return 1
        fi
        chmod +x "${out_bin}.tmp" 2>/dev/null || true
        mv -f "${out_bin}.tmp" "${out_bin}"
    done

    if [ -f "${SCRIPT_DIR}/${src_clean}/logging.json" ]; then
        cp -f "${SCRIPT_DIR}/${src_clean}/logging.json" "${out_dir}/logging.json"
    fi

    if [ -f "${SCRIPT_DIR}/${src_clean}/theme.css" ]; then
        cp -f "${SCRIPT_DIR}/${src_clean}/theme.css" "${out_dir}/theme.css"
    fi

    mkdir -p "${out_dir}/batch/incoming" "${out_dir}/batch/processing" "${out_dir}/batch/finished" "${out_dir}/batch/failed"

    echo "Successfully built tenant hook: ${mnemonic} (Linux & Darwin, amd64 & arm64)"
    return 0
}

target="${1:-all}"

if [ "$target" = "all" ]; then
    echo "Discovering and building all tenant hook sources..."
    count=0
    for dir in "${SCRIPT_DIR}"/*/; do
        [ -d "$dir" ] || continue
        dir_clean=$(basename "$dir")
        if [ "$dir_clean" = "deployments" ]; then
            continue
        fi
        mnemonic=$(echo "$dir_clean" | tr '[:upper:]' '[:lower:]')
        hook_file="${dir}/${mnemonic}.go"
        if [ -f "${hook_file}" ] && grep -Eq '^package[[:space:]]+main' "${hook_file}"; then
            build_tenant "$dir_clean"
            count=$((count + 1))
        fi
    done
    if [ $count -eq 0 ]; then
        echo "No tenant hook sources with <mnemonic>.go found."
    fi
else
    build_tenant "$target"
fi
