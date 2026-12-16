# Build with PowerShell 7, Android SDK 36.1, build tools 36.0.0 and JDK 21.
param([string]$Work = (Join-Path $env:TEMP 'RemoteAndroidBuild'))
$ErrorActionPreference='Stop'
if(!$env:ANDROID_HOME){$env:ANDROID_HOME="$env:LOCALAPPDATA\Android\Sdk"}
if(!$env:JAVA_HOME){$env:JAVA_HOME='C:\Program Files\Android\Android Studio\jbr'}
$bt="$env:ANDROID_HOME\build-tools\36.0.0"
$platform="$env:ANDROID_HOME\platforms\android-36.1\android.jar"
$java="$env:JAVA_HOME\bin"
$base=Split-Path $PSScriptRoot -Parent
$apk=Join-Path $base "Remote-Teclado-e-Mouse-2.1.1.apk"
$libs=Join-Path $Work "apklibs"
$stage=Join-Path $Work ("android-"+[Guid]::NewGuid().ToString("N"))
$sign=Join-Path $env:LOCALAPPDATA 'RemoteTecladoMouse\AndroidSigning'
New-Item -ItemType Directory -Force -Path $libs,"$stage\assets","$stage\classes","$stage\dex",$sign | Out-Null
$deps=@{
 'com/google/zxing/core/3.5.3/core-3.5.3'='8D8064C1636FDAEF7189DD9055C7D59950A8940A12F2293956446EC3C109FD82'
 'com/squareup/okhttp3/okhttp/4.12.0/okhttp-4.12.0'='B1050081B14BB7A3A7E55A4D3EF01B5DCFABC453B4573A4FC019767191D5F4E0'
 'com/squareup/okio/okio-jvm/3.6.0/okio-jvm-3.6.0'='67543F0736FC422AE927ED0E504B98BC5E269FDA0D3500579337CB713DA28412'
 'org/jetbrains/kotlin/kotlin-stdlib/1.9.22/kotlin-stdlib-1.9.22'='6ABE146C27864138B874CCCCFE5F534E3EB923C99A1B7B5D45494EE5694F3E0A'
 'org/jetbrains/annotations/13.0/annotations-13.0'='ACE2A10DC8E2D5FD34925ECAC03E4988B2C0F851650C94B8CEF49BA1BD111478'
}
function Assert-RemoteBuildStep([string]$name){if($LASTEXITCODE -ne 0){throw "$name failed ($LASTEXITCODE)"}}
$jars=foreach($dep in $deps.Keys){
 $f=Join-Path $libs "$(Split-Path $dep -Leaf).jar"
 if(!(Test-Path -LiteralPath $f)){Invoke-WebRequest -Uri "https://repo.maven.apache.org/maven2/$dep.jar" -OutFile $f}
 if((Get-FileHash $f).Hash -ne $deps[$dep]){throw "Hash mismatch $f"}
 $f
}
foreach($name in 'phone.html','style.css','phone.js'){
 Copy-Item -LiteralPath "$base\Fonte\web\$name" -Destination "$stage\assets\$name"
}
if(Test-Path "$PSScriptRoot\NOTICE.txt"){Copy-Item "$PSScriptRoot\NOTICE.txt" "$stage\assets\NOTICE.txt"}
& "$bt\aapt2.exe" compile --dir "$PSScriptRoot\res" -o "$stage\res.zip"
Assert-RemoteBuildStep "resources"
& "$bt\aapt2.exe" link -I $platform --manifest "$PSScriptRoot\AndroidManifest.xml" -A "$stage\assets" -o "$stage\base.apk" "$stage\res.zip"
Assert-RemoteBuildStep "manifest"
& "$java\javac.exe" -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$bt\core-lambda-stubs.jar;$platform" -classpath ($jars -join ';') -d "$stage\classes" "$PSScriptRoot\Main.java" "$PSScriptRoot\Scan.java" "$PSScriptRoot\FastSocketFactory.java"
Assert-RemoteBuildStep "javac"
& "$java\jar.exe" cf "$stage\app.jar" -C "$stage\classes" .
Assert-RemoteBuildStep "jar"
& "$java\java.exe" -Xmx1400m -cp "$bt\lib\d8.jar" com.android.tools.r8.D8 --release --min-api 28 --lib $platform --output "$stage\dex" "$stage\app.jar" @jars
Assert-RemoteBuildStep "dex"
& "$java\jar.exe" uf "$stage\base.apk" -C "$stage\dex" .
Assert-RemoteBuildStep "pack"
& "$bt\zipalign.exe" -p 4 "$stage\base.apk" "$stage\aligned.apk"
Assert-RemoteBuildStep "align"
$key="$sign\remote.p12"
$protect="$sign\password.dpapi"
if(!(Test-Path $protect)){
 if(Test-Path $key){throw 'Keystore exists without password storage'}
 $secret=[Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
 ConvertTo-SecureString -AsPlainText -Force -String $secret | ConvertFrom-SecureString | Set-Content -LiteralPath $protect
}
try {
 $env:REMOTE_PASS=[Net.NetworkCredential]::new('',(Get-Content -LiteralPath $protect | ConvertTo-SecureString)).Password
 if(!(Test-Path $key)){
  & "$java\keytool.exe" -genkeypair -storetype PKCS12 -keystore $key -alias remote -keyalg RSA -keysize 3072 -validity 10000 -storepass:env REMOTE_PASS -keypass:env REMOTE_PASS -dname 'CN=Remote Teclado e Mouse'
  Assert-RemoteBuildStep "key"
 }
 & "$java\java.exe" -jar "$bt\lib\apksigner.jar" sign --ks $key --ks-key-alias remote --ks-pass env:REMOTE_PASS --v4-signing-enabled false --out "$stage\release.apk" "$stage\aligned.apk"
 Assert-RemoteBuildStep "sign"
} finally {$env:REMOTE_PASS=$null}
& "$java\java.exe" -jar "$bt\lib\apksigner.jar" verify --verbose --print-certs "$stage\release.apk"
Assert-RemoteBuildStep "verify"
Copy-Item -LiteralPath "$stage\release.apk" -Destination $apk -Force
Get-FileHash $apk
