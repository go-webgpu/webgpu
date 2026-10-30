package wgpu

func platformHeaderLayoutCases() []headerLayoutCase {
	return []headerLayoutCase{
		{header: "WGPUSurfaceSourceXlibWindow", goType: surfaceSourceXlibWindow{}},
		{header: "WGPUSurfaceSourceWaylandSurface", goType: surfaceSourceWaylandSurface{}},
	}
}
