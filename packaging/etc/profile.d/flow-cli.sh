# ETL Madness Flow CLI environment setup (/opt/flow-cli).
# Appends /opt/flow-cli/bin to PATH so existing system binaries are never shadowed.

case ":${PATH:-}:" in
    *:/opt/flow-cli/bin:*) ;;
    *)
        if [ -n "${PATH:-}" ]; then
            export PATH="${PATH}:/opt/flow-cli/bin"
        else
            export PATH="/opt/flow-cli/bin"
        fi
        ;;
esac

# Expose /opt/flow-cli/share/info to GNU info while retaining default system paths.
case ":${INFOPATH:-}:" in
    *:/opt/flow-cli/share/info:*) ;;
    *)
        if [ -n "${INFOPATH:-}" ]; then
            export INFOPATH="${INFOPATH}:/opt/flow-cli/share/info:"
        else
            export INFOPATH="/opt/flow-cli/share/info:"
        fi
        ;;
esac

# Expose /opt/flow-cli/share/man to man while retaining default system paths.
case ":${MANPATH:-}:" in
    *:/opt/flow-cli/share/man:*) ;;
    *)
        if [ -n "${MANPATH:-}" ]; then
            export MANPATH="${MANPATH}:/opt/flow-cli/share/man"
        else
            export MANPATH=":/opt/flow-cli/share/man"
        fi
        ;;
esac
