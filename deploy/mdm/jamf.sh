#!/bin/sh
# Parameters 4–7 are the protected package directory, action, managed root and workspace.
set -eu
exec /bin/sh "${4:?package directory}/manage.sh" "${5:?action}" "${6:?root}" "${7:?workspace}"
