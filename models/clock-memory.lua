function predict(input)
    local cycles = input.fixed_cycles + input.n * input.cycles_per_byte
    local elapsed_ms = cycles / (input.clock * 1000000) + input.wait
    local memory_bytes = math.ceil(input.fixed_bytes + input.n * input.memory_factor)
    return elapsed_ms, memory_bytes
end
