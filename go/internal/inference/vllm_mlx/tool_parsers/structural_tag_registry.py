# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: Copyright contributors to the vLLM project
#
# Adapted for vllm-mlx: strip xgrammar deps, serve as a minimal stub.
# Structural tags require xgrammar which is not available in vllm-mlx.
# This module exposes the registry pattern and type-annotation stubs
# so downstream tool parsers can import the symbols without runtime
# errors. The ``get_model_structural_tag`` function returns ``None``
# for all models (no grammar-level constraint applied).

from collections.abc import Callable, Sequence
from typing import Any, Literal, TypeAlias

# ---------------------------------------------------------------------------
# Type aliases — StructuralTag is Any in vllm-mlx (no xgrammar).
# ---------------------------------------------------------------------------
StructuralTag: TypeAlias = Any   # xgrammar.StructuralTag supertype — Any stub category
FunctionToolParam: TypeAlias = dict[str, Any]
BuiltinToolParam: TypeAlias = dict[str, Any]

ToolChoice: TypeAlias = (
    Literal["none", "auto", "required"]
    | dict[str, Any]   # ChatCompletionNamedToolChoiceParam
    | dict[str, Any]   # ResponsesToolChoice
    | None
)
AllowedToolRef: TypeAlias = dict[str, object]
SimplifiedToolChoice: TypeAlias = Literal["auto", "required", "forced"]
StructuralTagBuilder: TypeAlias = Callable[
    [
        list[FunctionToolParam],
        list[BuiltinToolParam],
        SimplifiedToolChoice,
        bool,
    ],
    StructuralTag,
]

# ---------------------------------------------------------------------------
# Supported model tags — documented for reference but not functional.
# ---------------------------------------------------------------------------
XGRAMMAR_BUILTIN_STRUCTURAL_TAG_MODELS = frozenset(
    {
        "llama",
        "kimi",
        "deepseek_r1",
        "deepseek_v3_1",
        "qwen_3_5",
        "qwen_3_coder",
        "qwen_3",
        "harmony",
        "deepseek_v3_2",
        "glm_4_7",
        "deepseek_v4",
    }
)
VLLM_BUILTIN_STRUCTURAL_TAG_MODELS = frozenset({"hermes"})
SUPPORTED_STRUCTURAL_TAG_MODELS = (
    XGRAMMAR_BUILTIN_STRUCTURAL_TAG_MODELS | VLLM_BUILTIN_STRUCTURAL_TAG_MODELS
)

_VLLM_STRUCTURAL_TAG_REGISTRY: dict[str, StructuralTagBuilder] = {}


def register_vllm_structural_tag(model: str):
    """Register a vLLM-owned structural tag builder."""

    def decorator(func: StructuralTagBuilder) -> StructuralTagBuilder:
        _VLLM_STRUCTURAL_TAG_REGISTRY[model] = func
        return func

    return decorator


def _any_tool_strict(
    tools: Sequence[dict[str, Any]],
) -> bool:
    """Check whether any tool in the list has strict=True."""
    for tool in tools:
        if not isinstance(tool, dict):
            continue
        # OpenAI Responses-style: tool.strict
        if tool.get("strict") is True:
            return True
        # ChatCompletions-style: tool.function.strict
        func = tool.get("function")
        if isinstance(func, dict) and func.get("strict") is True:
            return True
    return False


def get_model_structural_tag(
    model: str,
    tools: Sequence[dict[str, Any]] | None,
    tool_choice: ToolChoice,
    reasoning: bool,
) -> StructuralTag | None:
    """Build a structural tag — stub that always returns None in vllm-mlx.

    In upstream vllm this delegates to xgrammar or vllm-owned tag builders[].
    Since xgrammar is not available in vllm-mlx, structural grammar constraints
    are not applied; tool parsing relies on post-hoc text extraction instead.

    Returns:
        Always None in vllm-mlx.
    """
    return None


def normalize_tool_choice(
    tools: list[dict[str, Any]],
    tool_choice: dict[str, Any] | str | None,
) -> tuple[list[FunctionToolParam], list[BuiltinToolParam], SimplifiedToolChoice]:
    """Normalize tool_choice into simplified form (stub).

    Returns:
        (function_tools, builtin_tools, simplified_choice).
        Simplified to "auto" always since we always return None from
        get_model_structural_tag.
    """
    return tools, [], "auto"