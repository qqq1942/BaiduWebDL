#!/bin/sh

cd /tmp

QPKG_NAME="BaiduWebDL"
QPKG_CONF=/etc/config/qpkg.conf
QPKG_DIR=$(/sbin/getcfg $QPKG_NAME Install_Path -f $QPKG_CONF)

BIN_PATH="$QPKG_DIR/baidu-web-dl"
PID_FILE="$QPKG_DIR/baidu-web-dl.pid"
DATA_DIR="$QPKG_DIR/data"
LOG_FILE="$DATA_DIR/baidu-web-dl.log"
LISTEN_PORT="8095"

resolve_default_dl_dir() {
	if [ -d "/share/Download" ]; then
		mkdir -p "/share/Download/BaiduNetdisk"
		chmod 777 "/share/Download/BaiduNetdisk" 2>/dev/null
		echo "/share/Download/BaiduNetdisk"
	elif [ -d "/share/Public" ]; then
		mkdir -p "/share/Public/BaiduNetdisk"
		chmod 777 "/share/Public/BaiduNetdisk" 2>/dev/null
		echo "/share/Public/BaiduNetdisk"
	else
		mkdir -p "$QPKG_DIR/downloads"
		echo "$QPKG_DIR/downloads"
	fi
}

stop_app() {
	if [ -f "$PID_FILE" ]; then
		PID=$(cat "$PID_FILE" 2>/dev/null)
		if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
			kill "$PID" 2>/dev/null
			i=0
			while [ $i -lt 5 ]; do
				kill -0 "$PID" 2>/dev/null || break
				sleep 1
				i=$(expr $i + 1)
			done
			kill -9 "$PID" 2>/dev/null
		fi
		rm -f "$PID_FILE"
	fi
}

start_app() {
	stop_app
	mkdir -p "$DATA_DIR"
	chmod +x "$BIN_PATH" 2>/dev/null
	DL_DIR=$(resolve_default_dl_dir)
	echo "[$(date)] Starting BaiduWebDL on :$LISTEN_PORT default_dl=$DL_DIR" >> "$LOG_FILE"
	"$BIN_PATH" \
		-listen ":$LISTEN_PORT" \
		-data "$DATA_DIR" \
		-download-dir "$DL_DIR" \
		</dev/null >> "$LOG_FILE" 2>&1 &
	echo $! > "$PID_FILE"
}

cd "$QPKG_DIR" || exit 1

case "$1" in
	start)
		ENABLED=$(/sbin/getcfg $QPKG_NAME Enable -u -d FALSE -f $QPKG_CONF)
		if [ "$ENABLED" != "TRUE" ]; then
			echo "$QPKG_NAME is disabled."
			exit 1
		fi
		start_app
		;;
	stop)
		stop_app
		;;
	restart)
		"$0" stop
		sleep 1
		"$0" start
		;;
	remove)
		stop_app
		;;
	*)
		echo "Usage: $0 {start|stop|restart}"
		exit 1
		;;
esac

exit 0
