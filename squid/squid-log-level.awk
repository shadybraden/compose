{ print ($4 ~ /DENIED/ ? "WARN " : "INFO ") $0; fflush() }
