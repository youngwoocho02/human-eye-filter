# Human Eye Filter

[English](README.md) | [Korean](README.ko.md) | [Japanese](README.ja.md)

> AI에 들어가기 전에 명령 출력을 읽기 쉬운 크기로 접어 주는 파이프 필터.

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**모드 선택 없음. 도구별 어댑터 없음. 그냥 `| hef`만 붙이면 됩니다.**

## 왜 필요한가

사람은 수천 글자 출력에서 필요한 줄만 빠르게 훑어봅니다. 하지만 AI 모델은 반복 경로, 중복 줄, 긴 ID, 거대한 덤프까지 모두 토큰으로 받습니다. `hef`는 사람이 건너뛰는 반복을 접어 토큰 낭비를 줄이고, 출력은 계속 읽을 수 있게 유지합니다.

`hef`는 명령 실행기가 아닙니다. 원래 명령은 그대로 두고, stdin으로 들어온 출력만 줄여 stdout으로 내보냅니다.

## RTK와의 차이

RTK는 command proxy입니다. 에이전트 훅이 `git status` 같은 명령을 `rtk git status`로 바꾸고, RTK가 그 명령을 명령별 필터로 처리합니다.

`hef`는 단순 출력 필터입니다. 명령을 대체하지 않고, 도구별 command wrapper도 필요 없고, 사용자가 mode를 고르지 않아도 됩니다. 원래 명령은 그대로 실행되고, `hef`는 stdout에 반복되는 패턴만 접습니다.

```sh
# RTK 방식
agent command -> hook rewrite -> rtk <command> -> command-specific filter

# HEF 방식
agent command -> original command runs -> stdout | hef -> pattern filters
```
## 설치

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/youngwoocho02/human-eye-filter/master/install.ps1 | iex
```
Linux / macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/youngwoocho02/human-eye-filter/master/install.sh | sh
```
## 빠른 사용

출력이 길 수 있는 명령 뒤에 `hef`를 붙입니다.

```sh
some-command | hef
```
## 어떻게 줄어드나

`hef`는 줄바꿈을 통일하고 ANSI 이스케이프 시퀀스, NUL 바이트, 줄 끝 공백을 제거합니다. 각 필터는 결과가 짧아질 때 적용합니다. 본문과 요약을 합쳐 정규화한 원문보다 짧고 두 출력 한도 이내일 때만 `--- hef summary ---` 아래에 적용한 필터와 줄·문자 수를 표시합니다. 아래 예시는 모두 실제 `hef` 출력입니다.

### 1. 반복되는 줄

연속으로 동일한 줄은 횟수와 함께 한 줄로 접힙니다.

```text
compiling module foo
warning: unused variable x
warning: unused variable x
warning: unused variable x
warning: unused variable x
done
```

```text
compiling module foo
warning: unused variable x (x4)
done

--- hef summary ---
filters=RepeatedLine lines=6->3 chars=133->57
```

### 2. 연속 번호 범위

연속 번호가 매겨진 파일이나 줄의 연속은 하나의 범위로 접힙니다.

```text
created file_001.tmp
created file_002.tmp
created file_003.tmp
created file_004.tmp
created file_005.tmp
created file_006.tmp
```

```text
created file_001..006.tmp (6 lines)

--- hef summary ---
filters=SequentialRange lines=6->1 chars=125->35
```

### 3. Grep 스타일 결과 파일별 그룹화

`path:line:text` 형태의 결과는 파일별로 묶이고, 공유하는 작업 공간 경로는 `$root` 별칭으로 끌어올려지며, 모든 결과를 그대로 남깁니다. 모든 줄이 `path:line` 결과일 때만 묶으므로, 다른 줄이 섞인 출력은 원래 순서를 유지합니다.

```text
C:/WorkSpace/proj/src/app/main.go:10:func main() {
C:/WorkSpace/proj/src/app/main.go:25:return
C:/WorkSpace/proj/src/app/main.go:41:log.Fatal(err)
C:/WorkSpace/proj/src/app/main.go:58:os.Exit(1)
C:/WorkSpace/proj/src/app/main.go:77:}
C:/WorkSpace/proj/src/db/store.go:12:type Store struct {
C:/WorkSpace/proj/src/db/store.go:30:func Open() {
```

```text
$root=C:/WorkSpace/proj/src
$root/app/main.go (5)
  10:func main() {
  25:return
  41:log.Fatal(err)
  58:os.Exit(1)
  77:}
$root/db/store.go (2)
  12:type Store struct {
  30:func Open() {

--- hef summary ---
filters=PathLineGroup lines=7->10 chars=341->189
```

### 4. 디렉터리별 파일 목록 그룹화

평탄한 파일 목록은 디렉터리별로 묶이고, 역시 `$root` 별칭을 공유합니다.

```text
C:/WorkSpace/proj/internal/core/router.go
C:/WorkSpace/proj/internal/core/handler.go
C:/WorkSpace/proj/internal/core/config.go
C:/WorkSpace/proj/internal/core/logger.go
C:/WorkSpace/proj/internal/core/server.go
C:/WorkSpace/proj/internal/core/client.go
C:/WorkSpace/proj/internal/api/routes.go
C:/WorkSpace/proj/internal/api/middleware.go
```

```text
$root=C:/WorkSpace/proj/internal
$root/api/ (2)
  middleware.go
  routes.go
$root/core/ (6)
  client.go
  config.go
  handler.go
  logger.go
  router.go
  server.go

--- hef summary ---
filters=DirectoryGroup lines=8->11 chars=338->164
```

### 5. 공통 prefix

여러 줄이 긴 공통 prefix(20자 이상)를 공유하면 `$prefix` 별칭으로 끌어올립니다.

```text
/var/lib/myapp/cache/session-alpha.bin
/var/lib/myapp/cache/session-beta.log
/var/lib/myapp/cache/session-gamma.tmp
/var/lib/myapp/cache/session-delta.dat
```

```text
$prefix1=/var/lib/myapp/cache/session-
$prefix1alpha.bin
$prefix1beta.log
$prefix1gamma.tmp
$prefix1delta.dat
```

### 6. Dictionary 토큰

길고 반복되는 문자열(24자 이상: GUID, URL, 경로)은 한 번만 정의하고 모든 위치에서 별칭으로 치환합니다.

```text
ref 550e8400-e29b-41d4-a716-446655440000 start
mid 550e8400-e29b-41d4-a716-446655440000 more
end 550e8400-e29b-41d4-a716-446655440000 tail
```

```text
$t1=550e8400-e29b-41d4-a716-446655440000
ref $t1 start
mid $t1 more
end $t1 tail
```

### 7. 한도 기반 샘플링

출력이 줄 한도(`-max-lines`)나 문자 한도(`-max-chars`)를 넘으면 정규화한 원문에서 `-focus` 키워드가 들어간 줄, 오류(한국어 오류 메시지 포함), 경고, 앞뒤 줄을 우선 골라 원래 순서대로 출력합니다. 다음 15줄에 `hef -max-lines 10`을 적용한 예입니다.

```text
starting build pipeline
loading dependency graph
resolving module versions
compiling core package
linking shared objects
generating documentation
optimizing image assets
ERROR undefined symbol in audio engine
running unit tests
measuring code coverage
packaging release archive
signing platform binaries
uploading to artifact store
notifying release channel
cleaning temporary workspace
```

```text
… <10 lines omitted>
starting build pipeline
optimizing image assets
ERROR undefined symbol in audio engine
running unit tests
cleaning temporary workspace
```

두 출력 한도에는 요약이 포함됩니다. 문자 수는 유니코드 코드 포인트 단위로 세며 마지막 줄바꿈은 제외합니다. 입력이 `-max-input-bytes`를 넘으면 앞뒤를 나눠 보존하고 중간을 생략했다고 표시합니다.

## 업데이트

```sh
hef update
hef update --check
```

`hef update --check`는 새 버전이 있는지 확인하고, `hef update`는 더 최신인 버전만 설치합니다. 업데이트할 파일의 이름을 확인하고 SHA-256 해시가 제공되면 검증합니다. 설치 스크립트와 업데이트 명령은 설치 폴더의 임시 파일에 다운로드를 마친 뒤 기존 실행 파일을 교체합니다.

## 옵션

| Flag                | Default   | Description |
| ------------------- | --------- | ----------- |
| `-max-lines`        | `160`     | 최대 출력 줄 수 |
| `-max-chars`        | `12000`   | 최대 출력 문자 수(유니코드 코드 포인트 기준) |
| `-max-input-bytes`  | `4194304` | 입력의 앞뒤에서 보존할 최대 바이트 수 |
| `-focus`            | _(none)_  | 우선 보존할 키워드 |
| `-raw-on-fail`      | `true`    | 줄이기 실패 시 원본 출력 |
| `-version`          | `false`   | 버전 출력 |

대부분의 실행에는 옵션이 필요 없습니다.

## 개발

```sh
gofmt -w .
go test ./...
go build ./...
```
## 라이선스

MIT. [LICENSE](LICENSE)를 참고하세요.
