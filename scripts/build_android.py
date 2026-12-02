"""Build the Android APK with the project's persistent signing key."""

import json
import os
from pathlib import Path
import shutil
import subprocess


root = Path(__file__).resolve().parents[1]
signing = root / ".android-signing"
environment = os.environ.copy()
password = signing / "password"
if "MYGO_ANDROID_KEYSTORE_PASSWORD" not in environment and password.exists():
    environment["MYGO_ANDROID_KEYSTORE_PASSWORD"] = password.read_text().strip()
command = ["go", "run", "github.com/egoist/mygo/cmd/mygo@v0.10.0"]
subprocess.run(command + ["build", "-platform", "android"], cwd=root, env=environment, check=True)
config = json.loads((root / "mygo.json").read_text())
package = root / "dist/android" / f"{config['slug']}-{config['version']}.apk"
destination = root / "dist/PureAgent-android.apk"
shutil.copyfile(package, destination)
print(destination)
