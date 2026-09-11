#!/bin/bash
# Что на самом деле ограничивает генератор: CPU или эфемерные порты.
#
# Три независимых сигнала, снимаемых одновременно:
#   1. cpu.stat  — nr_throttled/nr_periods. ЭТО и есть доказательство упора в
#      CPU. Под может стоять на своём лимите и не быть throttled — тогда лимит
#      его не ограничивает. И наоборот: throttling при 60% лимита = упор.
#   2. sockstat  — TCP inuse + tw против размера ip_local_port_range. Порты
#      держатся и живыми сокетами, и TIME_WAIT после каждого реконнекта.
#   3. pprof     — куда уходит CPU. syscall.Connect в топе = поиск свободного
#      порта, то есть симптом исчерпания портов, а не полезная работа.
export NO_PROXY="localhost,127.0.0.1,.2gis.ru,.2gis.io,.2gis.dev"
export no_proxy="$NO_PROXY"
unset all_proxy https_proxy http_proxy ALL_PROXY HTTPS_PROXY HTTP_PROXY

NS=${NS:-$(kubectl config view --minify -o jsonpath='{..namespace}' 2>/dev/null)}
NS=${NS:-default}
POD=$(kubectl -n "$NS" get pods -l app=openload-backend -o jsonpath='{.items[0].metadata.name}')
OUT=${1:-/dev/stdout}
EVERY=${2:-15}
TIMES=${3:-60}

{
  echo "# pod=$POD"
  echo "# ts nr_periods nr_throttled throttled_usec usage_usec tcp_inuse tcp_tw tcp_alloc"
  for _ in $(seq 1 "$TIMES"); do
    kubectl -n $NS exec "$POD" -c openload-backend -- sh -c '
      P=$(awk "/nr_periods/{print \$2}" /sys/fs/cgroup/cpu.stat)
      T=$(awk "/^nr_throttled/{print \$2}" /sys/fs/cgroup/cpu.stat)
      TU=$(awk "/throttled_usec/{print \$2}" /sys/fs/cgroup/cpu.stat)
      U=$(awk "/usage_usec/{print \$2}" /sys/fs/cgroup/cpu.stat)
      L=$(awk "/^TCP:/{print \$3, \$7, \$9}" /proc/net/sockstat)
      echo "$(date +%s) $P $T $TU $U $L"
    ' 2>/dev/null
    sleep "$EVERY"
  done
} >>"$OUT"
