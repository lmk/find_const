# find_const

C 헤더 파일(`.h`)에서 `#define` 상수와 `enum` 항목을 검색하고, 가능한 경우 실제 정수값까지 해석해 주는 CLI 도구입니다.  
이름으로 찾기(예: `EINVAL`)와 값으로 찾기(예: `22`, `0x16`)를 모두 지원합니다.

## 주요 기능

- 헤더 파일 전체 스캔 후 `#define` 상수 캐시 생성
- 상수 참조 체인 재귀 해석 (`A -> B -> C -> 10`)
- `sizeof(type)` 표현식 계산 지원
  - 기본 타입 크기 + `typedef struct` 레이아웃 추론
  - 필드 정렬/패딩을 반영한 구조체 크기 계산
- `enum` 값 계산 지원
  - 명시적 할당(`= ...`)과 자동 증가 값 모두 처리
  - 다른 `enum`/`#define` 참조도 가능한 범위에서 해석
- Resolved 결과를 사용자 홈 캐시에 저장하여 다음 실행 성능 개선

## 프로젝트 구조

- `main.go`: CLI 인자 파싱, 설정 로드, 검색 분기(이름/값)
- `config.go`: `find_const.yaml` 로드 및 기본값 구성
- `parser.go`: 헤더 파일 순회 및 `#define` 추출
- `cache.go`: 메모리 상수 캐시(`ConstCache`)
- `cachefile.go`: Resolved 캐시 파일 로드/저장 (`~/.find_const_cache.json`)
- `resolver.go`: 상수 표현식 해석, 산술식 평가, `sizeof` 치환
- `sizeof.go`: 타입/구조체 크기 계산 로직
- `enum.go`: enum 값 계산 로직
- `search.go`: 이름 검색/값 검색 출력 로직
- `patterns.go`: 정규식 패턴 및 전역 설정 변수
- `log.go`: `--verbose` 출력 유틸

## 동작 방식

1. 설정(`find_const.yaml`)에서 `searchPaths`와 `basicTypes`를 로드합니다.
2. `searchPaths`의 모든 `.h` 파일을 스캔해 `#define` 캐시를 구성합니다.
3. 모든 상수의 `Resolved` 값을 미리 계산합니다.
   - 캐시 파일이 유효하면 재사용
   - 없거나 만료되면 전체 재계산
4. 입력값이 숫자면 값 검색, 아니면 이름 검색을 수행합니다.
5. 검색 결과에 원본 라인과 해석값을 함께 출력합니다.

## 설치 및 빌드

```bash
cd ~/go/src/find_const
go build -o find_const
```

## 사용법

```bash
find_const [OPTIONS] <search_term>
```

옵션:

- `-r`, `--refresh`: Resolved 캐시를 무시하고 전체 재계산
- `-v`, `--verbose`: 진행 로그 출력

예시:

```bash
# 이름으로 검색
find_const EINVAL

# 값으로 검색(10진수)
find_const 22

# 값으로 검색(16진수 입력 가능)
find_const 0x16

# 캐시 강제 갱신 후 검색
find_const --refresh APCONF_SZ
```

## 설정 파일

기본 설정 파일 이름은 `find_const.yaml`입니다.

- 우선순위:
  1. 실행 파일과 같은 디렉터리의 `find_const.yaml`
  2. 현재 작업 디렉터리의 `find_const.yaml`
  3. 파일이 없으면 코드 내 기본값 사용

예시:

```yaml
basicTypes:
  int: 4
  long: 8
  "long long": 8
  uint32_t: 4
  size_t: 8

searchPaths:
  - /usr/include/
  - /home/xms/src/h
```

## 캐시

- 파일 경로: `~/.find_const_cache.json`
- 저장 내용: 상수별 `Resolved` 값
- 만료 기준: 7일
- `--refresh` 사용 시 캐시를 무시하고 재계산

## 현재 구현 기준 주의사항

- 함수형 매크로(`#define F(x) ...`)와 복잡한 전처리 문법은 완전 지원하지 않습니다.
- YAML 파서는 단순 구현이라 고급 YAML 문법(중첩/인용/멀티라인)에 제한이 있습니다.
- `sizeof` 계산은 C 컴파일러 수준의 완전한 ABI 재현이 아니라, 휴리스틱 기반 추정입니다.
- enum/상수 파싱은 정규식+텍스트 스캔 기반이므로 매우 복잡한 선언 형식에서 누락 가능성이 있습니다.

## 권장 개선 아이디어

- YAML 파서를 표준 라이브러리/검증된 패키지로 교체
- 전처리기 조건식(`#if/#elif`) 처리 정확도 개선
- 함수형 매크로 및 멀티라인 매크로 지원
- 타입/ABI 프로파일(32/64비트, packed 등) 선택 기능 추가
