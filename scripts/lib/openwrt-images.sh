#!/bin/sh
# OpenWrt test images, pinned by digest. Renovate updates them here (.github/renovate.json5);
# every script and mise task sources this file instead of repeating them.
export OPENWRT_ARM64_IMAGE=openwrt/rootfs:aarch64_generic-25.12.6@sha256:22f13387da208c0fb4150c41f3ec12e34cc5994a0717a49e50aa9f9ae6cb5e7b
export OPENWRT_AMD64_IMAGE=openwrt/rootfs:x86-64-24.10.8@sha256:9972a4b4747cd136abd597475d7b88c51a49fd849d0d53f069a2f4bf446061b9
