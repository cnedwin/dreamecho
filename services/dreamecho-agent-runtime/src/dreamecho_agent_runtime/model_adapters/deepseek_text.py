"""Explicit DeepSeek Flash Chat Completions protocol, with no routing authority.

Selected only by application construction. Generic OpenAI-shaped HTTP behavior
remains unchanged. Raw reasoning is discarded before candidates/observations;
transport evidence retains only the bounded original response hash and counts.
"""
import json

from .http_text import HttpTextProvider, HttpTextConfig, _system_prompt, _json, _known, _integer, _MAX_SAFE


class DeepSeekHttpTextProvider(HttpTextProvider):
    _finish_reasons = ("stop", "length", "tool_calls", "content_filter", "insufficient_system_resource", "aborted")

    def __init__(self, config: HttpTextConfig, **kwargs):
        super().__init__(config, **kwargs)
        if (config.model != "deepseek-flash" or
                (not config.development_loopback and config.endpoint != "https://api.deepseek.com/chat/completions")):
            raise ValueError("deepseek_text_configuration_invalid")

    def _request_body(self, user, output_limit):
        return json.dumps({"model": self.config.model, "messages": [
            {"role": "system", "content": _system_prompt(user)},
            {"role": "user", "content": json.dumps(user, ensure_ascii=False, allow_nan=False, separators=(",", ":"))}],
            "max_tokens": output_limit, "thinking": {"type": "disabled"}, "stream": False,
            "n": 1, "response_format": {"type": "json_object"}},
            ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode("utf-8")

    def _response_value(self, raw):
        value = _json(raw)
        # Normalize only documented vendor extensions. Generic shape validation,
        # candidate admission, transport deadlines and unknown outcomes remain shared.
        usage = value["usage"]
        required = {"prompt_tokens", "completion_tokens", "total_tokens",
                    "prompt_cache_hit_tokens", "prompt_cache_miss_tokens", "prompt_tokens_details"}
        if not _known(usage, required, {"completion_tokens_details"}):
            raise ValueError()
        if any(not _integer(usage[k], 0, _MAX_SAFE) for k in required - {"prompt_tokens_details"}):
            raise ValueError()
        hit, miss = usage["prompt_cache_hit_tokens"], usage["prompt_cache_miss_tokens"]
        if hit + miss != usage["prompt_tokens"]:
            raise ValueError()
        details = usage["prompt_tokens_details"]
        if (not _known(details, set(), {"cached_tokens"}) or
                ("cached_tokens" in details and (not _integer(details["cached_tokens"], 0, _MAX_SAFE) or details["cached_tokens"] != hit))):
            raise ValueError()
        details["cached_tokens"] = hit
        del usage["prompt_cache_hit_tokens"], usage["prompt_cache_miss_tokens"]
        choices = value["choices"]
        if type(choices) is not list or len(choices) != 1:
            raise ValueError()
        message = choices[0]["message"]
        if "reasoning_content" in message:
            reasoning = message.pop("reasoning_content")
            if reasoning is not None and not isinstance(reasoning, str):
                raise ValueError()
            # Never transfer this field into output text, errors, or usage observations.
        return value

