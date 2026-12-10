"""Make the pip-installed cuBLAS/cuDNN visible to CTranslate2.

The dynamic loader reads LD_LIBRARY_PATH only at process start, so setting it from Python
is not enough: we re-exec the CLI once with the nvidia lib dirs prepended.
"""

import os
import sys
from pathlib import Path

REEXEC_MARKER = "RH_CUDA_ENV_READY"
NVIDIA_PACKAGES = ("cublas", "cudnn")


def nvidia_lib_dirs() -> list[str]:
    try:
        import nvidia
    except ImportError:
        return []
    nvidia_roots = [Path(root) for root in nvidia.__path__]
    return [
        str(root / package / "lib")
        for root in nvidia_roots
        for package in NVIDIA_PACKAGES
        if (root / package / "lib").is_dir()
    ]


def ensure_cuda_libs_on_path() -> None:
    if os.environ.get(REEXEC_MARKER):
        return
    lib_dirs = nvidia_lib_dirs()
    if not lib_dirs:
        return
    current_path = os.environ.get("LD_LIBRARY_PATH", "")
    env = {
        **os.environ,
        REEXEC_MARKER: "1",
        "LD_LIBRARY_PATH": os.pathsep.join([*lib_dirs, current_path] if current_path else lib_dirs),
    }
    os.execve(sys.executable, [sys.executable, "-m", "rh", *sys.argv[1:]], env)
