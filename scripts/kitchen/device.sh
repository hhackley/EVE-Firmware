#!/system/bin/sh
set -eu
umask 077
cd /data/misc/eve
bin=/data/misc/lanovo/bin
service=$bin/lanovod
old=5490bb61a7ed290ee18ef553d17ec060dfb9f97455108e846c70a81c8a41d49b
new=@service@
app=@app@
verify(){
 hash=$(sha256sum "$1")
 [ "${hash%% *}" = "$2" ] || { echo "Unexpected $1"; exit 1; }
}
stopped(){
 [ "$(getprop init.svc.lanovod)" = stopped ] || return 1
 [ -z "$(pidof lanovod || true)" ]
}
stop_service(){
 if ! stopped; then
  setprop ctl.stop lanovod
  sleep 4
 fi
 stopped
}
[ "$(id -u)" = 0 ]
[ "$(getprop ro.board.platform)" = msm8953 ]
[ "$(stat -c %u:%a .)" = 0:700 ]
[ ! -L "$bin" ]
[ ! -L "$service" ]
verify terminal.json @profile@
case "$1" in
inspect)
 [ -z "$(pidof eve-pilot eve-pilot-r || true)" ]
 [ "$(getprop init.svc.audioserver)" != running ]
 verify "$service" "$old"
 verify "$bin/lanovo-surface" b455832a43f7140199debd87f7a75a7fff25700b9d185bfd70b1a569ef82110a
 [ -s authority ]
 [ -s /data/misc/wifi/lanovo_wpa.conf ]
 [ ! -e baseline ]
 [ ! -e release.json ]
 [ ! -e panel.next ]
 [ ! -e service.next ]
 [ "$(getprop init.svc.lanovod)" = running ]
 verify "/proc/$(pidof lanovod)/exe" "$old"
 echo "Kitchen Phase 2 confirmed"
 ;;
install)
 verify "$service" "$old"
 verify service.next "$new"
 verify panel.next "$app"
 if [ ! -e phase2.saved ]; then cp "$service" phase2.saved; fi
 verify phase2.saved "$old"
 chmod 700 phase2.saved service.next panel.next
 mv panel.next "$bin/eve-$app"
 verify "$bin/eve-$app" "$app"
 echo "$app" > baseline
 sync
 stop_service
 mv -f service.next "$service"
 sync
 verify "$service" "$new"
 stopped
 echo "Installed and stopped"
 ;;
start)
 stopped
 verify "$service" "$new"
 verify "$bin/eve-$app" "$app"
 if [ "$(getprop init.svc.lanovo_surface)" != running ]; then
  setprop ctl.start lanovo_surface
  sleep 3
 fi
 [ "$(getprop init.svc.lanovo_surface)" = running ]
 setprop ctl.start lanovod
 echo "Start requested"
 ;;
status)
 echo "service=$(getprop init.svc.lanovod) surface=$(getprop init.svc.lanovo_surface)"
 cat connectivity.status
 if [ -f panel.status ]; then cat panel.status; echo; fi
 ;;
restore)
 verify phase2.saved "$old"
 verify "$service" "$new"
 cp phase2.saved restore.next
 chmod 700 restore.next
 verify restore.next "$old"
 stop_service
 mv -f restore.next "$service"
 sync
 verify "$service" "$old"
 stopped
 echo "Phase 2 restored and stopped"
 ;;
resume)
 stopped
 verify "$service" "$old"
 setprop ctl.start lanovod
 ;;
*) exit 1;;
esac
